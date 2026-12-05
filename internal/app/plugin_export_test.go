package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuluo-yx/mory/internal/library"
	"github.com/yuluo-yx/mory/internal/plugins"
)

func exampleExporter(t *testing.T) *plugins.Plugin {
	t.Helper()
	b, err := os.ReadFile("../../examples/plugins/Static site.js")
	if err != nil {
		t.Fatal(err)
	}
	p, err := plugins.Compile("Static site.js", string(b))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestExportPluginSnapshot(t *testing.T) {
	p := exampleExporter(t)
	note := library.Note{ID: "stable-id", Title: "Article title", Source: "# Heading\n\nBody\n", Format: "markdown"}
	out, err := preparePluginExport(p, note)
	if err != nil {
		t.Fatal(err)
	}
	if out.Title != note.Title || out.Markdown == nil || *out.Markdown != note.Source || out.Assets == nil || out.Assets.ContentDir != "content/articles" {
		t.Fatal(out)
	}
	if note.Source != "# Heading\n\nBody\n" {
		t.Fatal("export modified the note")
	}
	// The host passes metadata without imposing any publication format.
	inspect, err := plugins.Compile("Metadata", `export function exportDocument(input) { return {markdown: JSON.stringify(input)}; }`)
	if err != nil {
		t.Fatal(err)
	}
	note.Created = time.Date(2026, 11, 29, 10, 20, 30, 0, time.UTC)
	note.Cover = "assets/cover.png"
	metadata, err := preparePluginExport(inspect, note)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"id":"stable-id"`, `"date":"2026-11-29 10:20:30"`, `"cover":"assets/cover.png"`} {
		if !strings.Contains(*metadata.Markdown, want) {
			t.Fatalf("missing %s in %s", want, *metadata.Markdown)
		}
	}
}

func TestExportPluginRegistrationAndIsolation(t *testing.T) {
	a := testApp(t)
	path := filepath.Join(a.lib.Dir, "plugins", "Custom.js")
	writeTest(t, path, `export function exportDocument({markdown}) { return { markdown }; }`)
	a.reloadPlugins()
	a.createNote("Original", "Draft")
	a.exportOpen = true
	tt := ui.NewTester(a.view, 1000, 720)
	if !tt.HasText("Export Custom") {
		t.Fatal("export plugin missing from menu")
	}
	a.lib.Settings.DisabledPlugins["User: Custom"] = true
	tt.Frame()
	if tt.HasText("Export Custom") {
		t.Fatal("disabled exporter is visible")
	}
	delete(a.lib.Settings.DisabledPlugins, "User: Custom")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	a.reloadPlugins()
	tt.Frame()
	if tt.HasText("Export Custom") {
		t.Fatal("removed exporter is visible")
	}
	p := exampleExporter(t)
	// Without a native window these entry points must not open dialogs or edit.
	a.choosePluginExport(p)
	a.runPlugin(p)
	if a.current.Source != "Original" {
		t.Fatal("export changed source")
	}
}

func TestPluginExportWriteAndXML(t *testing.T) {
	p := exampleExporter(t)
	out, err := preparePluginExport(p, library.Note{ID: "xml", Title: "XML title", Format: "xml", Source: "<p>XML body</p>"})
	if err != nil || !strings.Contains(*out.Markdown, "XML body") {
		t.Fatal(out, err)
	}
	transform, err := plugins.Compile("Transform", `export function transform() { return { message: "ok" }; }`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := preparePluginExport(transform, library.Note{}); err == nil {
		t.Fatal("transform accepted as exporter")
	}
	dir := t.TempDir()
	source := "Text"
	path := filepath.Join(dir, "Article.md")
	if err := writePluginExport(path, dir, "id", plugins.Output{Markdown: &source}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != source {
		t.Fatal(string(b), err)
	}
	if err := writePluginExport(path, dir, "id", plugins.Output{}); err == nil {
		t.Fatal("missing output accepted")
	}
	missing := "![Missing](missing.png)"
	if err := writePluginExport(path, dir, "id", plugins.Output{Markdown: &missing}); err == nil {
		t.Fatal("missing image accepted")
	}
	b, _ = os.ReadFile(path)
	if string(b) != source {
		t.Fatal("failed export overwrote article")
	}
}
