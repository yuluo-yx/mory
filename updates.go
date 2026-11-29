package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/yuluo-yx/mory/internal/appupdate"
)

// Build metadata also identifies development binaries without a macOS bundle.
//
//go:embed mygo.json
var applicationMetadata []byte

var checkLatestRelease = func(ctx context.Context) (*appupdate.Release, error) {
	return appupdate.Check(ctx, &http.Client{Timeout: 15 * time.Second},
		"https://api.github.com/repos/yuluo-yx/mory/releases/latest", applicationVersion(), runtime.GOARCH)
}

type updateResult struct {
	release *appupdate.Release
	err     error
}

type updateState struct {
	checking bool
	checked  bool
	result   updateResult
	pending  chan updateResult
}

func applicationVersion() string {
	if version := mygo.App.Version(); version != "" && version != "dev" {
		return version
	}
	var metadata struct {
		Version string `json:"version"`
	}
	_ = json.Unmarshal(applicationMetadata, &metadata)
	return metadata.Version
}

func (a *app) checkForUpdates() {
	a.settingsOpen, a.helpOpen, a.settingsTab = true, false, "About"
	if a.updates.checking {
		return
	}
	a.updates.checking = true
	pending := make(chan updateResult, 1)
	a.updates.pending = pending
	check := checkLatestRelease
	// Only the UI thread mutates state; the worker publishes one bounded result.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		release, err := check(ctx)
		pending <- updateResult{release: release, err: err}
	}()
}

func (a *app) pollUpdates(c *ui.Context) {
	if !a.updates.checking {
		return
	}
	select {
	case result := <-a.updates.pending:
		a.updates.result = result
		a.updates.checking, a.updates.checked = false, true
		a.updates.pending = nil
	default:
	}
	if a.updates.checking {
		c.After(100 * time.Millisecond)
	}
}

func (a *app) updateSettings(c *ui.Context) {
	if !a.updates.checked && !a.updates.checking {
		a.checkForUpdates()
	}
	if a.updates.checking {
		c.After(100 * time.Millisecond)
	}
	settingsCard(c, a.tr("Software update"), func() {
		status, button := a.tr("Mory is up to date."), a.tr("Check for updates")
		switch {
		case a.updates.checking:
			status, button = a.tr("Checking for updates…"), a.tr("Checking…")
		case a.updates.result.err != nil:
			status, button = a.tr("Could not check for updates. Check your connection and try again."), a.tr("Retry")
		case a.updates.result.release != nil:
			status = a.trf("New version %s is available", strings.TrimPrefix(a.updates.result.release.Version, "v"))
			button = a.tr("Download update")
		}
		ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Text(c, status).Label(a.tr("Update status")).Value(status).Grow(1).MinWidth(0)
			if ui.Button(c, button).Disabled(a.updates.checking).Shrink(0).Clicked() {
				if release := a.updates.result.release; release != nil && a.updates.result.err == nil {
					a.fail(openExternal(release.DownloadURL))
				} else {
					a.checkForUpdates()
					c.After(100 * time.Millisecond)
				}
			}
		})
		if a.updates.result.release != nil && !a.updates.checking && a.updates.result.err == nil {
			ui.Text(c, a.tr("Download the installer, then replace Mory in Applications. Your library is kept.")).FontSize(13).TextColor(c.Theme().TextMuted)
		}
	})
}

func (a *app) updateBadge(c *ui.Context) {
	if a.updates.result.release == nil || a.updates.result.err != nil {
		return
	}
	if ui.PrimaryButton(c, a.tr("Update")).Label(a.tr("Show available update")).Padding(3, 10).Radius(12).Clicked() {
		a.settingsOpen, a.helpOpen, a.settingsTab = true, false, "About"
	}
}
