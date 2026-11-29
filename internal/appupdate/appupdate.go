// Package appupdate checks stable Mory releases without downloading or installing assets.
package appupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultEndpoint is the official stable release endpoint.
const DefaultEndpoint = "https://api.github.com/repos/yuluo-yx/mory/releases/latest"

const maxResponseSize = 1 << 20

// Release identifies a newer stable version and its official macOS installer.
type Release struct {
	Version     string
	DownloadURL string
}

type releaseResponse struct {
	TagName    string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

type waitFunc func(context.Context, time.Duration) error

// Check returns a newer stable release, or nil when no update is available.
// Versions accept an optional leading v. Version preserves the release tag.
// An empty endpoint uses DefaultEndpoint; a nil client uses http.DefaultClient.
// Only arm64 and amd64 are supported. Deadlines come from ctx and client.
// Rate limits, server errors and timeouts are retried at most once in total.
func Check(ctx context.Context, client *http.Client, endpoint, currentVersion, arch string) (*Release, error) {
	return check(ctx, client, endpoint, currentVersion, arch, waitContext)
}

func check(ctx context.Context, client *http.Client, endpoint, currentVersion, arch string, wait waitFunc) (*Release, error) {
	current, err := parseVersion(currentVersion)
	if err != nil {
		return nil, fmt.Errorf("invalid current version: %w", err)
	}
	if arch != "arm64" && arch != "amd64" {
		return nil, fmt.Errorf("unsupported architecture %q: use arm64 or amd64", arch)
	}
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	if client == nil {
		client = http.DefaultClient
	}
	var data []byte
	for attempt := 0; attempt < 2; attempt++ {
		var delay time.Duration
		var retry bool
		data, delay, retry, err = fetch(ctx, client, endpoint)
		if err == nil {
			break
		}
		if !retry || attempt == 1 {
			return nil, err
		}
		if err = wait(ctx, delay); err != nil {
			return nil, fmt.Errorf("wait to retry release check: %w", err)
		}
	}
	var response releaseResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, fmt.Errorf("decode release response: %w", err)
	}
	if response.Draft || response.Prerelease {
		return nil, nil
	}
	latest, err := parseVersion(response.TagName)
	if err != nil {
		return nil, fmt.Errorf("invalid release tag: %w", err)
	}
	if latest.prerelease {
		return nil, fmt.Errorf("release tag %q is a prerelease, not a stable version", response.TagName)
	}
	if !latest.newerThan(current) {
		return nil, nil
	}
	name := "mory-" + strings.TrimPrefix(response.TagName, "v") + "-macos-" + arch + ".dmg"
	var download string
	for _, asset := range response.Assets {
		if asset.Name != name {
			continue
		}
		if download != "" {
			return nil, fmt.Errorf("release %s has duplicate asset %q; fix the release assets", response.TagName, name)
		}
		u, err := url.Parse(asset.URL)
		expectedPath := "/yuluo-yx/mory/releases/download/" + response.TagName + "/" + name
		if err != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil ||
			u.Path != expectedPath || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" {
			return nil, fmt.Errorf("asset %q must use its official HTTPS GitHub release download URL", name)
		}
		download = asset.URL
	}
	if download == "" {
		return nil, fmt.Errorf("release %s is missing asset %q; check the release assets for %s", response.TagName, name, arch)
	}
	return &Release{Version: response.TagName, DownloadURL: download}, nil
}

func fetch(ctx context.Context, client *http.Client, endpoint string) ([]byte, time.Duration, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, 0, false, fmt.Errorf("create release request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "mory-appupdate")
	resp, err := client.Do(req)
	if err != nil {
		return fetchError(ctx, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		delay := 2 * time.Second
		retry := resp.StatusCode >= 500 && resp.StatusCode <= 599
		if resp.StatusCode == http.StatusTooManyRequests {
			delay = retryAfter(resp.Header.Get("Retry-After"), time.Now())
			retry = true
		}
		return nil, delay, retry, fmt.Errorf("release endpoint returned HTTP %d (%s)", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize+1))
	if err != nil {
		return fetchError(ctx, err)
	}
	if len(data) > maxResponseSize {
		return nil, 0, false, fmt.Errorf("release response exceeds %d bytes", maxResponseSize)
	}
	return data, 0, false, nil
}

func fetchError(ctx context.Context, err error) ([]byte, time.Duration, bool, error) {
	if ctx.Err() != nil {
		return nil, 0, false, fmt.Errorf("release request canceled: %w", ctx.Err())
	}
	var timeout net.Error
	return nil, 2 * time.Second, errors.As(err, &timeout) && timeout.Timeout(), fmt.Errorf("fetch release: %w", err)
}

func retryAfter(value string, now time.Time) time.Duration {
	value = strings.TrimSpace(value)
	// Bound integer conversion so a malicious header cannot overflow Duration.
	if seconds, err := strconv.ParseUint(value, 10, 63); err == nil && seconds <= uint64((1<<63-1)/time.Second) {
		return time.Duration(seconds) * time.Second
	}
	if date, err := http.ParseTime(value); err == nil {
		if date.Before(now) {
			return 0
		}
		return date.Sub(now)
	}
	return 20 * time.Second
}

func waitContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ctx.Err()
	}
}

type version struct {
	parts      [3]string
	prerelease bool
}

func parseVersion(value string) (version, error) {
	invalid := fmt.Errorf("%q is not a semantic version", value)
	value = strings.TrimPrefix(value, "v")
	core, build, hasBuild := strings.Cut(value, "+")
	if hasBuild && !validIdentifiers(build, false) {
		return version{}, invalid
	}
	core, pre, hasPre := strings.Cut(core, "-")
	if hasPre && !validIdentifiers(pre, true) {
		return version{}, invalid
	}
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return version{}, invalid
	}
	v := version{prerelease: hasPre}
	for i, part := range parts {
		if !numeric(part) || (len(part) > 1 && part[0] == '0') {
			return version{}, invalid
		}
		v.parts[i] = part
	}
	return v, nil
}

func validIdentifiers(value string, rejectLeadingZero bool) bool {
	for _, part := range strings.Split(value, ".") {
		if part == "" || (rejectLeadingZero && numeric(part) && len(part) > 1 && part[0] == '0') {
			return false
		}
		for _, c := range part {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '-') {
				return false
			}
		}
	}
	return true
}

func numeric(value string) bool {
	if value == "" {
		return false
	}
	for _, c := range value {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// SemVer numeric components have no size limit. Compare digit counts before
// lexical order to avoid integer overflow; build metadata has no precedence.
// The remote version is always stable, so prerelease identifiers need no order.
func (v version) newerThan(current version) bool {
	for i, part := range v.parts {
		other := current.parts[i]
		if len(part) != len(other) {
			return len(part) > len(other)
		}
		if part != other {
			return part > other
		}
	}
	return current.prerelease
}
