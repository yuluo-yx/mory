// Package exportfiles exports Markdown and attachments using a declarative layout.
package exportfiles

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/yuluo-yx/mory/internal/document"
	"github.com/yuluo-yx/mory/internal/library"
)

// Serialize exports so rollback cannot remove another export's newly reused file.
var exportMu sync.Mutex

type attachment struct {
	name string
	data []byte
}

type transaction struct {
	files, dirs []string
}

// Layout maps a content subtree and its attachment directory to published URLs.
// Directories are relative to the discovered root. An empty layout uses an assets
// directory beside the article and relative URLs.
type Layout struct {
	ContentDir        string   `json:"contentDir"`
	AssetDir          string   `json:"assetDir"`
	URLPrefix         string   `json:"urlPrefix"`
	FrontmatterFields []string `json:"frontmatterFields,omitempty"`
}

// Export validates all references before writing attachments, then atomically
// commits the article. Relative inputs are confined to assetRoot.
func Export(path, source, assetRoot, stableID string, layout Layout) error {
	exportMu.Lock()
	defer exportMu.Unlock()
	if !safeID(stableID) {
		return fmt.Errorf("invalid stable ID: %q", stableID)
	}
	if err := layout.validate(); err != nil {
		return err
	}
	target, root, err := destination(path, layout.ContentDir)
	if err != nil {
		return err
	}
	if layout.ContentDir == "" {
		layout.AssetDir, layout.URLPrefix = "assets", "assets"
	}
	refs, err := references(source, layout.FrontmatterFields)
	if err != nil {
		return err
	}
	// Open the source lazily: an article with no local assets needs no asset root.
	var assets *os.Root
	defer func() {
		if assets != nil {
			assets.Close()
		}
	}()
	dir := filepath.Join(root, filepath.FromSlash(layout.AssetDir), stableID)
	if err := checkPath(root, dir); err != nil {
		return err
	}
	pending := map[string]attachment{}
	var order []string
	for i := range refs {
		r := &refs[i]
		u, err := url.Parse(r.value)
		if err != nil {
			return fmt.Errorf("invalid attachment URL %q: %w", r.value, err)
		}
		if u.Scheme != "" || u.Host != "" || u.Path == "" {
			continue
		}
		if strings.HasPrefix(u.Path, layout.URLPrefix+"/") {
			mapped, err := os.OpenRoot(filepath.Join(root, filepath.FromSlash(layout.AssetDir)))
			if err != nil {
				return err
			}
			f, err := mapped.Open(filepath.FromSlash(strings.TrimPrefix(u.Path, layout.URLPrefix+"/")))
			mapped.Close()
			if err != nil {
				return fmt.Errorf("published attachment %q: %w", u.Path, err)
			}
			info, statErr := f.Stat()
			f.Close()
			if statErr != nil {
				return statErr
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("published attachment is not a regular file: %s", u.Path)
			}
			continue
		}
		// Root-relative site navigation is not a local attachment.
		if strings.HasPrefix(u.Path, "/") {
			continue
		}
		if strings.Contains(u.Path, "\\") {
			return fmt.Errorf("invalid local attachment path: %q", u.Path)
		}
		if assets == nil {
			assets, err = os.OpenRoot(assetRoot)
			if err != nil {
				return fmt.Errorf("open asset root: %w", err)
			}
		}
		data, err := readAsset(assets, filepath.FromSlash(u.Path))
		if err != nil {
			return err
		}
		sum := fmt.Sprintf("%x", sha256.Sum256(data))
		a, ok := pending[sum]
		if !ok {
			name, err := assetName(dir, sum, filepath.Ext(u.Path), data)
			if err != nil {
				return err
			}
			a = attachment{name: name, data: data}
			pending[sum] = a
			order = append(order, sum)
		}
		u.Path = layout.URLPrefix + "/" + stableID + "/" + a.name
		u.RawPath = ""
		r.replacement = r.encode(u.String())
	}
	output := replaceReferences(source, refs)
	tx := &transaction{}
	rollback := func(cause error) error {
		return errors.Join(cause, tx.rollback())
	}
	if err := tx.mkdir(root, filepath.Dir(target)); err != nil {
		return rollback(err)
	}
	if len(order) > 0 {
		if err := tx.mkdir(root, dir); err != nil {
			return rollback(err)
		}
	}
	for _, sum := range order {
		a := pending[sum]
		path := filepath.Join(dir, a.name)
		// Reserve exclusively; existing resources must never be overwritten.
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			if err := identical(path, a.data); err != nil {
				return rollback(err)
			}
			continue
		}
		if err != nil {
			return rollback(err)
		}
		tx.files = append(tx.files, path)
		if err := f.Close(); err != nil {
			return rollback(err)
		}
		if err := library.AtomicWrite(path, a.data); err != nil {
			return rollback(err)
		}
	}
	if err := library.AtomicWrite(target, []byte(output)); err != nil {
		return rollback(err)
	}
	return nil
}

func safeID(id string) bool {
	if id == "" || id == "." || id == ".." {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func (l Layout) validate() error {
	if l.ContentDir == "" && l.AssetDir == "" && l.URLPrefix == "" {
		return nil
	}
	for _, dir := range []string{l.ContentDir, l.AssetDir} {
		if dir == "." || !filepath.IsLocal(filepath.FromSlash(dir)) || strings.Contains(dir, "\\") || strings.Contains(dir, ":") {
			return fmt.Errorf("layout directories must be safe relative paths: %q", dir)
		}
		for _, part := range strings.Split(dir, "/") {
			if part == "" || part == "." || part == ".." {
				return fmt.Errorf("layout directories must not contain empty or traversal components: %q", dir)
			}
		}
	}
	u, err := url.Parse(l.URLPrefix)
	if err != nil || u.Scheme != "" || u.Host != "" || !strings.HasPrefix(l.URLPrefix, "/") || strings.HasPrefix(l.URLPrefix, "//") || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || strings.ContainsAny(l.URLPrefix, "\\%?# \t\r\n") {
		return fmt.Errorf("layout URL prefix must be a safe absolute site path")
	}
	for _, part := range strings.Split(l.URLPrefix[1:], "/") {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("layout URL prefix must not contain empty or traversal components")
		}
	}
	return nil
}

func destination(path, contentDir string) (string, string, error) {
	if path == "" || strings.ToLower(filepath.Ext(path)) != ".md" {
		return "", "", fmt.Errorf("export destination must be a .md file")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", "", err
	}
	if contentDir == "" {
		root, err := filepath.EvalSymlinks(filepath.Dir(abs))
		if err != nil {
			return "", "", err
		}
		target := filepath.Join(root, filepath.Base(abs))
		if err := checkPath(root, target); err != nil {
			return "", "", err
		}
		return target, root, nil
	}
	for root := filepath.Dir(abs); ; root = filepath.Dir(root) {
		layouts := filepath.Join(root, filepath.FromSlash(contentDir))
		rel, err := filepath.Rel(layouts, abs)
		if err == nil && filepath.IsLocal(rel) && rel != "." {
			canonical, err := filepath.EvalSymlinks(root)
			if err != nil {
				return "", "", err
			}
			p := filepath.Join(canonical, filepath.FromSlash(contentDir))
			if err := checkPath(canonical, p); err != nil {
				return "", "", err
			}
			info, err := os.Stat(p)
			if err != nil {
				return "", "", err
			}
			if !info.IsDir() {
				return "", "", fmt.Errorf("layout directory required: %s", p)
			}
			target := filepath.Join(canonical, filepath.FromSlash(contentDir), rel)
			if err := checkPath(canonical, target); err != nil {
				return "", "", err
			}
			return target, canonical, nil
		}
		if filepath.Dir(root) == root {
			break
		}
	}
	return "", "", fmt.Errorf("destination must be inside an existing content directory: %s", contentDir)
}

// Reject symlinks in write paths; AtomicWrite operates on ordinary filesystem paths.
func checkPath(root, path string) error {
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) {
		return fmt.Errorf("write path escapes layout root: %s", path)
	}
	current := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink in export path: %s", current)
		}
	}
	return nil
}

func readAsset(root *os.Root, path string) ([]byte, error) {
	f, err := root.Open(path)
	if err != nil {
		return nil, fmt.Errorf("read attachment %q: %w", path, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, &document.AssetError{Name: path, Reason: "not-file"}
	}
	if info.Size() > document.MaxAssetBytes {
		return nil, &document.AssetError{Name: path, Reason: "too-large", Size: info.Size()}
	}
	data, err := io.ReadAll(io.LimitReader(f, document.MaxAssetBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > document.MaxAssetBytes {
		return nil, &document.AssetError{Name: path, Reason: "too-large", Size: int64(len(data))}
	}
	return data, nil
}

func assetName(dir, sum, ext string, data []byte) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	for _, entry := range entries {
		if entry.Name() == sum || strings.HasPrefix(entry.Name(), sum+".") {
			if err := identical(filepath.Join(dir, entry.Name()), data); err != nil {
				return "", err
			}
			return entry.Name(), nil
		}
	}
	ext = strings.ToLower(ext)
	// Keep conventional extensions without allowing URL delimiters in output names.
	for _, c := range strings.TrimPrefix(ext, ".") {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			ext = ""
			break
		}
	}
	return sum + ext, nil
}

func identical(path string, data []byte) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("attachment is not a regular file: %s", path)
	}
	if info.Size() != int64(len(data)) {
		return fmt.Errorf("attachment content collision: %s", path)
	}
	existing, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(existing, data) {
		return fmt.Errorf("attachment content collision: %s", path)
	}
	return nil
}

func (tx *transaction) mkdir(root, dir string) error {
	if err := checkPath(root, dir); err != nil {
		return err
	}
	rel, _ := filepath.Rel(root, dir)
	current := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		if err := os.Mkdir(current, 0o755); err == nil {
			tx.dirs = append(tx.dirs, current)
		} else if !errors.Is(err, os.ErrExist) {
			return err
		}
	}
	return nil
}

func (tx *transaction) rollback() error {
	var result error
	for i := len(tx.files) - 1; i >= 0; i-- {
		result = errors.Join(result, os.Remove(tx.files[i]))
	}
	for i := len(tx.dirs) - 1; i >= 0; i-- {
		result = errors.Join(result, os.Remove(tx.dirs[i]))
	}
	return result
}
