package exportfiles

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuluo-yx/mory/internal/document"
)

func put(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func fixture(t *testing.T) (string, string, string, Layout) {
	t.Helper()
	root, assets := t.TempDir(), t.TempDir()
	l := Layout{ContentDir: "content/notes", AssetDir: "static/media", URLPrefix: "/media", FrontmatterFields: []string{"cover"}}
	if err := os.MkdirAll(filepath.Join(root, "content/notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root, filepath.Join(root, "content/notes/deep/note.md"), assets, l
}

func TestExportReferencesAndRepeat(t *testing.T) {
	root, target, assets, l := fixture(t)
	payload := "\x89PNG\r\n\x00original bytes"
	for _, name := range []string{"pic.png", "a(b).PNG", "space image.png", "duplicate.jpg", "a'b.png"} {
		put(t, filepath.Join(assets, name), payload)
	}
	put(t, filepath.Join(root, "static/media/existing.svg"), "existing")
	source := "---\r\ntitle: Keep\r\ncover: 'pic.png' # comment\r\nimage: ignored.png\r\n---\r\n" +
		"![a](pic.png \"title\") [attachment](a(b).PNG#view) ![space](<space image.png>)\n" +
		"![reference][ ID ] [link][id] ![short] ![collapsed][]\n\n" +
		"[id]: <duplicate.jpg> 'title'\n[short]: pic.png\n[collapsed]:\n  pic.png\n\n" +
		"inline <IMG alt='keep' SRC = 'pic.png?q=1&amp;x=2'>\n\n<img src=pic.png><img src=\"a&#39;b.png\">\n\n" +
		"[anchor](#section) [page](/docs/start) [external](https://example.com/a.png) ![data](data:image/png;base64,AA==)\n" +
		"![http](http://example.com/a.png) ![cdn](//example.com/a.png) ![kept](/media/existing.svg)\n" +
		"`![inline](missing.png)`\n\n~~~md\n![fenced](missing.png)\n<img src='missing.png'>\n~~~\n\n    ![indented](missing.png)\n\n<!-- <img src='missing.png'> -->\n"
	if err := Export(target, source, assets, "stable-1", l); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("%x.png", sha256.Sum256([]byte(payload)))
	url := "/media/stable-1/" + name
	out := get(t, target)
	for _, want := range []string{"cover: '" + url + "' # comment", "![a](" + url + " \"title\")", "[attachment](" + url + "#view)", "![space](<" + url + ">)", "[id]: <" + url + "> 'title'", "SRC = '" + url + "?q=1&amp;x=2'", "<img src=" + url + ">"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	for _, unchanged := range []string{"image: ignored.png", "[anchor](#section)", "[page](/docs/start)", "[external](https://example.com/a.png)", "![data](data:image/png;base64,AA==)", "![kept](/media/existing.svg)", "`![inline](missing.png)`", "![fenced](missing.png)", "    ![indented](missing.png)", "<!-- <img src='missing.png'> -->"} {
		if !strings.Contains(out, unchanged) {
			t.Errorf("changed %q", unchanged)
		}
	}
	dir := filepath.Join(root, "static/media/stable-1")
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("dedup: %v %v", entries, err)
	}
	if get(t, filepath.Join(dir, name)) != payload {
		t.Fatal("attachment bytes changed")
	}
	info, _ := os.Stat(filepath.Join(dir, name))
	if err := Export(target, source, assets, "stable-1", l); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(filepath.Join(dir, name))
	if !os.SameFile(info, after) {
		t.Fatal("existing asset was rewritten")
	}
	if get(t, target) != out {
		t.Fatal("repeat export changed output")
	}
	if err := Export(target, out, "missing-source-root", "stable-1", l); err != nil {
		t.Fatal(err)
	}
}

func TestPreflightPreservesArticle(t *testing.T) {
	for _, source := range []string{"![a](pic.png) ![missing](missing.png)", "![missing](/media/missing.png)", "![dir](.)", "![dir](/media/)", "![bad](bad%ZZ.png)", "![escape](../outside.png)", "![escape](%2e%2e/outside.png)", "![escape](escape.png)", "![bad](<a\\b.png>)"} {
		t.Run(source, func(t *testing.T) {
			root, target, assets, l := fixture(t)
			put(t, target, "original")
			put(t, filepath.Join(assets, "pic.png"), "data")
			put(t, filepath.Join(root, "static/media/keep.png"), "keep")
			if err := os.Symlink(filepath.Join(root, "static/media/keep.png"), filepath.Join(assets, "escape.png")); err != nil {
				t.Fatal(err)
			}
			if err := Export(target, source, assets, "id", l); err == nil {
				t.Fatal("expected failure")
			}
			if get(t, target) != "original" {
				t.Fatal("article changed on failure")
			}
			if get(t, filepath.Join(root, "static/media/keep.png")) != "keep" {
				t.Fatal("existing resource changed")
			}
			if _, err := os.Stat(filepath.Join(root, "static/media/id")); !os.IsNotExist(err) {
				t.Fatal("preflight created files")
			}
		})
	}
}

func TestRollbackOnlyNewFiles(t *testing.T) {
	root, target, assets, l := fixture(t)
	put(t, filepath.Join(assets, "old.png"), "old")
	put(t, filepath.Join(assets, "new.png"), "new")
	good := filepath.Join(filepath.Dir(target), "good.md")
	if err := Export(good, "![old](old.png)", assets, "id", l); err != nil {
		t.Fatal(err)
	}
	oldName := fmt.Sprintf("%x.png", sha256.Sum256([]byte("old")))
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Export(target, "![old](old.png) ![new](new.png)", assets, "id", l); err == nil {
		t.Fatal("expected article write failure")
	}
	entries, err := os.ReadDir(filepath.Join(root, "static/media/id"))
	if err != nil || len(entries) != 1 || entries[0].Name() != oldName {
		t.Fatalf("rollback lost existing resources: %v %v", entries, err)
	}
	if get(t, filepath.Join(root, "static/media/id", oldName)) != "old" {
		t.Fatal("existing resource changed")
	}
	// A fresh asset directory is removed after the same final-write failure.
	if err := Export(target, "![new](new.png)", assets, "fresh", l); err == nil {
		t.Fatal("expected failure")
	}
	if _, err := os.Stat(filepath.Join(root, "static/media/fresh")); !os.IsNotExist(err) {
		t.Fatal("new directory survived rollback")
	}
}

func TestPathValidation(t *testing.T) {
	root, target, _, l := fixture(t)
	for _, id := range []string{"", ".", "..", "a/b", "a\\b", "%2e", "a b", "x?y"} {
		if err := Export(target, "body", "", id, l); err == nil {
			t.Errorf("accepted ID %q", id)
		}
	}
	for _, path := range []string{"", filepath.Join(root, "note.txt"), filepath.Join(root, "note.md"), filepath.Join(root, "content/notes-other/note.md")} {
		if err := Export(path, "body", "", "id", l); err == nil {
			t.Errorf("accepted path %q", path)
		}
	}
	for _, change := range []Layout{
		{ContentDir: "../content", AssetDir: "assets", URLPrefix: "/media"},
		{ContentDir: "/content", AssetDir: "assets", URLPrefix: "/media"},
		{ContentDir: ".", AssetDir: "assets", URLPrefix: "/media"},
		{ContentDir: "content//notes", AssetDir: "assets", URLPrefix: "/media"},
		{ContentDir: "content/notes", AssetDir: "assets/../escape", URLPrefix: "/media"},
		{ContentDir: "content/notes", AssetDir: "assets\\escape", URLPrefix: "/media"},
		{ContentDir: "content/notes", AssetDir: "assets", URLPrefix: "https://example.com"},
		{ContentDir: "content/notes", AssetDir: "assets", URLPrefix: "//evil"},
		{ContentDir: "content/notes", AssetDir: "assets", URLPrefix: "/media/.."},
		{ContentDir: "content/notes", AssetDir: "assets", URLPrefix: "/media/%2e"},
		{ContentDir: "content/notes", AssetDir: "assets", URLPrefix: "/media?q=x"},
		{ContentDir: "content/notes"},
	} {
		if err := Export(target, "body", "", "id", change); err == nil {
			t.Errorf("accepted layout %+v", change)
		}
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "content/notes/linked")); err != nil {
		t.Fatal(err)
	}
	if err := Export(filepath.Join(root, "content/notes/linked/note.md"), "body", "", "id", l); err == nil {
		t.Fatal("accepted symlink destination")
	}
	if err := os.Symlink(outside, filepath.Join(root, "static")); err != nil {
		t.Fatal(err)
	}
	if err := Export(target, "body", "", "id", l); err == nil {
		t.Fatal("accepted symlink asset directory")
	}
}

func TestDefaultsAndAssetLimits(t *testing.T) {
	dir, assets := t.TempDir(), t.TempDir()
	put(t, filepath.Join(assets, "file.bin"), "bytes")
	target := filepath.Join(dir, "note.md")
	if err := Export(target, "[file](file.bin)", assets, "id", Layout{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(get(t, target), "assets/id/") {
		t.Fatal("missing default relative URL")
	}
	if err := Export(target, get(t, target), "", "id", Layout{}); err != nil {
		t.Fatal(err)
	}
	if err := Export(filepath.Join(dir, "missing/note.md"), "body", "", "id", Layout{}); err == nil {
		t.Fatal("expected missing parent")
	}
	root, target, assets, l := fixture(t)
	_ = root
	f, err := os.Create(filepath.Join(assets, "large.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(document.MaxAssetBytes + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if err := Export(target, "![large](large.png)", assets, "id", l); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("missing size limit: %v", err)
	}
	if err := Export(target, "![missing](file.png)", filepath.Join(assets, "missing"), "id", l); err == nil {
		t.Fatal("expected asset root error")
	}
	if err := Export(target, "![directory](/media/id)", assets, "id", l); err == nil {
		t.Fatal("expected missing mapped directory")
	}
}

func TestContentAddressCollisionAndReuse(t *testing.T) {
	for _, existing := range []string{"same", "different", "size", "directory", "symlink"} {
		t.Run(existing, func(t *testing.T) {
			root, target, assets, l := fixture(t)
			put(t, filepath.Join(assets, "pic.png"), "same")
			name := fmt.Sprintf("%x.jpg", sha256.Sum256([]byte("same")))
			path := filepath.Join(root, "static/media/id", name)
			switch existing {
			case "same":
				put(t, path, "same")
			case "different":
				put(t, path, "xxxx")
			case "size":
				put(t, path, "bad")
			case "directory":
				if err := os.MkdirAll(path, 0o755); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				put(t, path+".target", "same")
				if err := os.Symlink(path+".target", path); err != nil {
					t.Fatal(err)
				}
			}
			err := Export(target, "![pic](pic.png)", assets, "id", l)
			if existing == "same" {
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(get(t, target), name) {
					t.Fatal("did not reuse alternative extension")
				}
			} else if err == nil {
				t.Fatal("expected collision error")
			}
		})
	}
}
