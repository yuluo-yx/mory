package exportfiles

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFrontmatterScalars(t *testing.T) {
	for _, value := range []string{"pic.png # keep", "\"pic.png\" # keep", "'a''b.png'", "\"a\\u0020b.png\"", "null", "~", "", "# comment"} {
		t.Run(value, func(t *testing.T) {
			_, target, assets, l := fixture(t)
			for _, name := range []string{"pic.png", "a'b.png", "a b.png"} {
				put(t, filepath.Join(assets, name), "bytes")
			}
			source := "\ufeff---\ncover:\t" + value + "\n...\nBody"
			if err := Export(target, source, assets, "id", l); err != nil {
				t.Fatal(err)
			}
			out := get(t, target)
			if !strings.HasPrefix(out, "\ufeff---\n") || !strings.HasSuffix(out, "\n...\nBody") {
				t.Fatal("front matter formatting changed")
			}
			if strings.Contains(value, "png") && !strings.Contains(out, "/media/id/") {
				t.Fatalf("scalar not rewritten: %s", out)
			}
		})
	}
	for _, value := range []string{"\"unclosed", "'unclosed", "\"bad\\q.png\"", "|", "[]", "{url: pic.png}", "&alias pic.png"} {
		t.Run("invalid-"+value, func(t *testing.T) {
			_, target, assets, l := fixture(t)
			if err := Export(target, "---\ncover: "+value+"\n---\n", assets, "id", l); err == nil {
				t.Fatal("expected scalar error")
			}
		})
	}
	for _, source := range []string{"---\ncover: pic.png", "---\ncover: pic.png\n---", "---\ncover: pic.png\n---\n"} {
		_, target, assets, l := fixture(t)
		put(t, filepath.Join(assets, "pic.png"), "bytes")
		err := Export(target, source, assets, "id", l)
		if strings.Contains(source, "\n---") {
			if err != nil {
				t.Fatal(err)
			}
		} else if err == nil {
			t.Fatal("expected unterminated front matter")
		}
	}
	// Fields not declared by the caller are not interpreted as attachment paths.
	_, target, assets, l := fixture(t)
	l.FrontmatterFields = nil
	if err := Export(target, "---\ncover: missing.png\n---\n", assets, "id", l); err != nil {
		t.Fatal(err)
	}
}

func TestMarkdownSyntaxAndExclusions(t *testing.T) {
	for _, source := range []string{
		"![a [nested] label](pic.png)",
		"![escaped \\] bracket](pic.png)",
		"![`code ] label`](pic.png)",
		"![``code ] label``](pic.png)",
		"![unmatched ` label](pic.png)",
		"[![image](pic.png)](https://example.com)",
		"> ![image][r]\n>\n> [r]: pic.png\n",
		"![image][r]\n\n- [r]: pic.png\n",
		"![image][r]\n\n1. [r]: pic.png\n",
		"paragraph\n[r]: pic.png\n\n![image][r]\n\n[r]: pic.png\n",
		"![ref][r]\n\n```\n[r]: missing.png\n```\n\n[r]: pic.png\n[r]: missing.png\n",
		"![escaped](a\\(b\\).png)",
	} {
		t.Run(source, func(t *testing.T) {
			_, target, assets, l := fixture(t)
			put(t, filepath.Join(assets, "pic.png"), "data")
			put(t, filepath.Join(assets, "a(b).png"), "data")
			if err := Export(target, source, assets, "id", l); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(get(t, target), "/media/id/") {
				t.Fatalf("missing rewritten reference: %s", get(t, target))
			}
		})
	}
	_, target, _, l := fixture(t)
	source := "<https://example.com/a.png>\n\n<img alt='empty' src>\n\n`<img src=missing.png>`\n\n~~~\n[r]: missing.png\n~~~\n\nText ![not a link] \n"
	if err := Export(target, source, "missing", "id", l); err != nil {
		t.Fatal(err)
	}
	if get(t, target) != source {
		t.Fatal("non-attachment text changed")
	}
}

func TestFilesystemFailures(t *testing.T) {
	t.Run("content is file", func(t *testing.T) {
		root := t.TempDir()
		put(t, filepath.Join(root, "content/notes"), "file")
		l := Layout{ContentDir: "content/notes", AssetDir: "static", URLPrefix: "/static"}
		if err := Export(filepath.Join(root, "content/notes/note.md"), "body", "", "id", l); err == nil {
			t.Fatal("expected content directory error")
		}
	})
	t.Run("missing content", func(t *testing.T) {
		root := t.TempDir()
		l := Layout{ContentDir: "content/notes", AssetDir: "static", URLPrefix: "/static"}
		if err := Export(filepath.Join(root, "content/notes/note.md"), "body", "", "id", l); err == nil {
			t.Fatal("expected missing content error")
		}
	})
	t.Run("symlink content", func(t *testing.T) {
		root, outside := t.TempDir(), t.TempDir()
		if err := os.Symlink(outside, filepath.Join(root, "content")); err != nil {
			t.Fatal(err)
		}
		l := Layout{ContentDir: "content", AssetDir: "static", URLPrefix: "/static"}
		if err := Export(filepath.Join(root, "content/note.md"), "body", "", "id", l); err == nil {
			t.Fatal("expected content symlink error")
		}
	})
	t.Run("default symlink article", func(t *testing.T) {
		dir := t.TempDir()
		put(t, filepath.Join(dir, "existing.md"), "existing")
		if err := os.Symlink(filepath.Join(dir, "existing.md"), filepath.Join(dir, "note.md")); err != nil {
			t.Fatal(err)
		}
		if err := Export(filepath.Join(dir, "note.md"), "body", "", "id", Layout{}); err == nil {
			t.Fatal("expected symlink error")
		}
	})
	t.Run("asset parent is file", func(t *testing.T) {
		root, target, assets, l := fixture(t)
		put(t, filepath.Join(root, "static"), "file")
		put(t, filepath.Join(assets, "pic.png"), "data")
		if err := Export(target, "![x](pic.png)", assets, "id", l); err == nil {
			t.Fatal("expected asset write error")
		}
	})
	t.Run("mapped directory", func(t *testing.T) {
		root, target, assets, l := fixture(t)
		if err := os.MkdirAll(filepath.Join(root, "static/media/directory"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := Export(target, "![x](/media/directory)", assets, "id", l); err == nil {
			t.Fatal("expected regular-file error")
		}
	})
	t.Run("invalid extension", func(t *testing.T) {
		_, target, assets, l := fixture(t)
		put(t, filepath.Join(assets, "file.bad-ext"), "data")
		if err := Export(target, "[file](file.bad-ext)", assets, "id", l); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(get(t, target), ".bad-ext") {
			t.Fatal("unsafe extension retained")
		}
	})
	// Internal primitives also reject callers escaping the transaction root.
	dir := t.TempDir()
	if err := checkPath(dir, filepath.Dir(dir)); err == nil {
		t.Fatal("accepted path outside root")
	}
	if err := (&transaction{}).mkdir(dir, filepath.Dir(dir)); err == nil {
		t.Fatal("accepted mkdir outside root")
	}
	if err := identical(filepath.Join(dir, "missing"), nil); err == nil {
		t.Fatal("missing resource considered identical")
	}
	put(t, filepath.Join(dir, "file"), "data")
	if err := (&transaction{}).mkdir(dir, filepath.Join(dir, "file/child")); err == nil {
		t.Fatal("accepted file as parent")
	}
}
