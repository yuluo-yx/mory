package main

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestWebSearchBrowserLaunch(t *testing.T) {
	oldFind, oldRun := findLinkBrowser, runLinkBrowser
	t.Cleanup(func() { findLinkBrowser, runLinkBrowser = oldFind, oldRun })
	findLinkBrowser = func(name string) (string, error) {
		if name != "Google Chrome" {
			return "", errors.New("browser is not installed")
		}
		return "/Applications/Google Chrome.app", nil
	}
	var command string
	var args []string
	runLinkBrowser = func(path string, values ...string) error { command, args = path, values; return nil }
	raw := "https://example.test/?q=$(touch%20file)&x=';open%20other'"
	if err := platformOpenWebURL(raw, "Google Chrome"); err != nil {
		t.Fatal(err)
	}
	if command != "/usr/bin/open" || !reflect.DeepEqual(args, []string{"-a", "/Applications/Google Chrome.app", "--", raw}) {
		t.Fatal("URL or app path was interpreted as command text", command, args)
	}
	command = ""
	if err := platformOpenWebURL(raw, "Firefox"); err == nil || command != "" {
		t.Fatal("missing browser silently launched", err, command)
	}
	runLinkBrowser = func(string, ...string) error { return errors.New("launch denied") }
	if err := platformOpenWebURL(raw, "Google Chrome"); err == nil || !strings.Contains(err.Error(), "launch denied") {
		t.Fatal("launcher failure was hidden", err)
	}
	if got := discoverLinkBrowsers(); !reflect.DeepEqual(got, []string{"System", "Google Chrome"}) {
		t.Fatal("browser options include uninstalled apps", got)
	}
}

func TestWebSearchBrowserChoicesCached(t *testing.T) {
	oldFind, oldCache := findLinkBrowser, cachedLinkBrowsers
	t.Cleanup(func() { findLinkBrowser, cachedLinkBrowsers = oldFind, oldCache })
	calls := 0
	findLinkBrowser = func(string) (string, error) { calls++; return "/Applications/Browser.app", nil }
	cachedLinkBrowsers = sync.OnceValue(discoverLinkBrowsers)
	first := availableLinkBrowsers()
	first[0] = "Changed"
	second := availableLinkBrowsers()
	if calls != len(linkBrowserBundles) || len(second) != len(linkBrowserBundles)+1 || second[0] != "System" {
		t.Fatal("settings repeated discovery or mutated its cache", calls, second)
	}
}

func TestWebSearchNativeCommandResult(t *testing.T) {
	// Verify the real exec boundary without opening a browser or external URL.
	if err := runLinkBrowser("/usr/bin/true"); err != nil {
		t.Fatal(err)
	}
	if err := runLinkBrowser("/usr/bin/false"); err == nil {
		t.Fatal("native process failure was hidden")
	}
}

func TestWebSearchInstalledBrowserDiscovery(t *testing.T) {
	if _, err := installedLinkBrowser("arbitrary.app; open something"); err == nil {
		t.Fatal("unlisted application accepted")
	}
	// Exercise Launch Services itself without launching a browser. Safari ships
	// with macOS; other browsers may or may not be installed on a developer host.
	path, err := installedLinkBrowser("Safari")
	if err != nil || !strings.HasSuffix(path, "/Safari.app") {
		t.Fatal("Safari discovery failed", path, err)
	}
	for _, browser := range linkBrowserBundles {
		path, err := installedLinkBrowser(browser.name)
		if err != nil && !strings.Contains(err.Error(), "not installed") {
			t.Fatal("unexpected discovery error", browser.name, path, err)
		}
	}
}
