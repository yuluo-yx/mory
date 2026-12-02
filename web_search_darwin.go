package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var linkBrowserBundles = []struct{ name, bundle string }{
	{"Safari", "com.apple.Safari"},
	{"Google Chrome", "com.google.Chrome"},
	{"Firefox", "org.mozilla.firefox"},
	{"Microsoft Edge", "com.microsoft.edgemac"},
	{"Brave", "com.brave.Browser"},
}

// Launch Services finds registered apps even outside /Applications. The fixed
// bundle allowlist prevents a persisted preference from naming arbitrary apps.
var loadBrowserAppKit = sync.OnceValues(func() (uintptr, error) {
	return purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL)
})

var findLinkBrowser = installedLinkBrowser
var runLinkBrowser = func(path string, args ...string) error {
	output, err := exec.Command(path, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func installedLinkBrowser(name string) (string, error) {
	bundle := ""
	for _, browser := range linkBrowserBundles {
		if browser.name == name {
			bundle = browser.bundle
			break
		}
	}
	if bundle == "" {
		return "", fmt.Errorf("unsupported browser %q", name)
	}
	if _, err := loadBrowserAppKit(); err != nil {
		return "", fmt.Errorf("load browser discovery: %w", err)
	}
	// Autorelease pools belong to an OS thread, including background launches.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	workspace := objc.ID(objc.GetClass("NSWorkspace")).Send(objc.RegisterName("sharedWorkspace"))
	bytes := append([]byte(bundle), 0)
	identifier := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), &bytes[0])
	appURL := workspace.Send(objc.RegisterName("URLForApplicationWithBundleIdentifier:"), identifier)
	if appURL == 0 {
		return "", fmt.Errorf("%s is not installed", name)
	}
	path := objc.Send[string](appURL.Send(objc.RegisterName("path")), objc.RegisterName("UTF8String"))
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() || !filepath.IsAbs(path) {
		return "", fmt.Errorf("%s is not installed at %q", name, path)
	}
	return path, nil
}

// Settings render every frame. Cache installed choices for this process, while
// every launch still resolves the app again so uninstalling cannot fake success.
var cachedLinkBrowsers = sync.OnceValue(discoverLinkBrowsers)

func availableLinkBrowsers() []string {
	return append([]string(nil), cachedLinkBrowsers()...)
}

func discoverLinkBrowsers() []string {
	options := []string{"System"}
	for _, browser := range linkBrowserBundles {
		if _, err := findLinkBrowser(browser.name); err == nil {
			options = append(options, browser.name)
		}
	}
	return options
}

func platformOpenWebURL(raw, browser string) error {
	path, err := findLinkBrowser(browser)
	if err != nil {
		return err
	}
	// Pass the URL as one argument after --; no shell or AppleScript evaluates it.
	if err := runLinkBrowser("/usr/bin/open", "-a", path, "--", raw); err != nil {
		return fmt.Errorf("open link in %s: %w", browser, err)
	}
	return nil
}
