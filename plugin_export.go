package main

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/yuluo-yx/mory/internal/blocks"
	"github.com/yuluo-yx/mory/internal/document"
	"github.com/yuluo-yx/mory/internal/exportfiles"
	"github.com/yuluo-yx/mory/internal/library"
	"github.com/yuluo-yx/mory/internal/plugins"
)

// preparePluginExport transforms a snapshot; exporting never edits the source note.
func preparePluginExport(p *plugins.Plugin, note library.Note) (plugins.Output, error) {
	if !p.Exporter {
		return plugins.Output{}, fmt.Errorf("%s: not an export plugin", p.Name)
	}
	md := note.Source
	if note.Format == "xml" {
		doc, err := blocks.Parse(md, note.Format)
		if err != nil {
			return plugins.Output{}, err
		}
		md = doc.Root.Markdown()
	}
	return p.Run(context.Background(), plugins.Input{
		Title: note.Title, Markdown: md, ID: note.ID,
		Date: note.Created.Format("2006-01-02 15:04:05"), Cover: note.Cover,
	})
}

func writePluginExport(path, root, id string, out plugins.Output) error {
	if out.Markdown == nil {
		return fmt.Errorf("export plugin did not return markdown")
	}
	var layout exportfiles.Layout
	if out.Assets != nil {
		layout = *out.Assets
	}
	return exportfiles.Export(path, *out.Markdown, root, id, layout)
}

func (a *app) choosePluginExport(p *plugins.Plugin) {
	if a.current == nil || a.win == nil || !p.Exporter || a.lib.Settings.DisabledPlugins[p.Name] {
		return
	}
	a.capture()
	a.flushSource()
	note := *a.current
	root := a.assetRoot()
	out, err := preparePluginExport(p, note)
	if a.fail(err) {
		return
	}
	title := out.Title
	if title == "" {
		title = note.Title
	}
	options := mygo.SaveDialogOptions{
		Parent: a.win, Title: a.tr("Export ") + p.Name,
		DefaultPath: document.Filename(title) + ".md",
		Filters:     []mygo.FileFilter{{Name: "Markdown", Extensions: []string{"md"}}},
	}
	go func() {
		path, err := saveDialog(options)
		if err == nil && path != "" {
			if filepath.Ext(path) == "" {
				path += ".md"
			}
			err = writePluginExport(path, root, note.ID, out)
		}
		a.win.Update(func() {
			if !a.fail(err) && path != "" {
				a.status = "Exported " + filepath.Base(path)
			}
		})
	}()
}
