package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuluo-yx/mory/internal/appupdate"
)

func TestAboutUpdateStatesAndActions(t *testing.T) {
	for _, language := range []string{"en", "zh-CN"} {
		t.Run(language, func(t *testing.T) {
			a := testApp(t)
			a.lib.Settings.Language = language
			a.createNote("Keep this text", "Update test")
			note, source := a.current, a.current.Source
			a.settingsOpen, a.settingsTab = true, "About"
			tt := ui.NewTester(a.view, 1000, 620)
			if updateStatus(tt, a) != a.tr("Mory is up to date.") {
				t.Fatal("missing up-to-date status")
			}
			version, ok := tt.Access(a.tr("Application version"))
			if !ok || version.Value != applicationVersion() || version.Value == "" {
				t.Fatal("missing application version", version)
			}
			previous := checkLatestRelease
			t.Cleanup(func() { checkLatestRelease = previous })
			called, finish := make(chan struct{}), make(chan struct{})
			checkLatestRelease = func(ctx context.Context) (*appupdate.Release, error) {
				close(called)
				select {
				case <-finish:
					return nil, errors.New("offline")
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
			click(t, tt, a.tr("Check for updates"))
			select {
			case <-called:
			case <-time.After(time.Second):
				t.Fatal("check did not start")
			}
			tt.Frame()
			if updateStatus(tt, a) != a.tr("Checking for updates…") {
				t.Fatal("missing checking status")
			}
			button, ok := tt.Access(a.tr("Checking…"))
			if !ok || !button.Disabled {
				t.Fatal("checking button is not disabled", button)
			}
			a.checkForUpdates()
			close(finish)
			waitForUpdate(t, a, tt)
			if updateStatus(tt, a) != a.tr("Could not check for updates. Check your connection and try again.") {
				t.Fatal("missing actionable failure")
			}
			checkLatestRelease = func(context.Context) (*appupdate.Release, error) {
				return &appupdate.Release{Version: "0.0.5", DownloadURL: "https://github.com/yuluo-yx/mory/releases/download/v0.0.5/mory-0.0.5-macos-arm64.dmg"}, nil
			}
			click(t, tt, a.tr("Retry"))
			waitForUpdate(t, a, tt)
			if updateStatus(tt, a) != a.trf("New version %s is available", "0.0.5") {
				t.Fatal("missing available version")
			}
			previousOpen := openExternal
			t.Cleanup(func() { openExternal = previousOpen })
			var destination string
			openExternal = func(url string) error { destination = url; return nil }
			click(t, tt, a.tr("Download update"))
			if destination != a.updates.result.release.DownloadURL {
				t.Fatal("download did not open the release installer", destination)
			}
			for _, label := range []string{"Show available update", "Download update", "Back from settings"} {
				r, ok := tt.Find(a.tr(label))
				if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 1000 || r.Y+r.H > 620 {
					t.Fatal("update control is outside the window", label, r)
				}
			}
			click(t, tt, a.tr("Back from settings"))
			click(t, tt, a.tr("Show available update"))
			if !a.settingsOpen || a.settingsTab != "About" || a.current != note || note.Source != source {
				t.Fatal("update badge lost document state or failed navigation")
			}
		})
	}
}

func TestAboutChecksOnFirstVisit(t *testing.T) {
	a := testApp(t)
	a.updates.checked = false
	a.settingsOpen, a.settingsTab = true, "About"
	previous := checkLatestRelease
	t.Cleanup(func() { checkLatestRelease = previous })
	checkLatestRelease = func(context.Context) (*appupdate.Release, error) { return nil, nil }
	tt := ui.NewTester(a.view, 1280, 820)
	waitForUpdate(t, a, tt)
	if !a.updates.checked || updateStatus(tt, a) != "Mory is up to date." || !strings.Contains(applicationVersion(), ".") {
		t.Fatal("first about visit did not check or report a version")
	}
}

func updateStatus(tt *ui.Tester, a *app) string {
	status, _ := tt.Access(a.tr("Update status"))
	return status.Value
}

func waitForUpdate(t *testing.T, a *app, tt *ui.Tester) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for a.updates.checking {
		tt.Frame()
		if time.Now().After(deadline) {
			t.Fatal("update check did not finish")
		}
		time.Sleep(time.Millisecond)
	}
	tt.Frame()
}
