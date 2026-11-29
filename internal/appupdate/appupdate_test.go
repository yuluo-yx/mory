package appupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func releaseJSON(tag, arch string) string {
	name := "mory-" + strings.TrimPrefix(tag, "v") + "-macos-" + arch + ".dmg"
	return fmt.Sprintf(`{"tag_name":%q,"draft":false,"prerelease":false,"assets":[{"name":%q,"browser_download_url":%q}]}`,
		tag, name, "https://github.com/yuluo-yx/mory/releases/download/"+tag+"/"+name)
}

func serveJSON(t *testing.T, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Accept") != "application/vnd.github+json" || r.Header.Get("User-Agent") == "" {
			t.Errorf("unexpected request: %s %v", r.Method, r.Header)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCheckVersions(t *testing.T) {
	for _, tc := range []struct {
		name, current, latest, arch string
		update                      bool
	}{
		{"arm64 update", "v0.0.3", "v0.0.4", "arm64", true},
		{"amd64 update", "0.0.3", "v0.0.4", "amd64", true},
		{"same", "v0.0.4", "v0.0.4", "arm64", false},
		{"older", "v0.0.5", "v0.0.4", "arm64", false},
		{"double digit patch", "v0.0.9", "v0.0.10", "arm64", true},
		{"double digit patch older", "v0.0.10", "v0.0.9", "arm64", false},
		{"minor", "0.9.99", "0.10.0", "arm64", true},
		{"major", "9.99.99", "10.0.0", "arm64", true},
		{"lower major", "10.0.0", "9.99.99", "arm64", false},
		{"lower minor", "0.10.0", "0.9.99", "arm64", false},
		{"current prerelease", "v0.0.4-rc.1", "v0.0.4", "arm64", true},
		{"current future prerelease", "v0.0.5-alpha", "v0.0.4", "arm64", false},
		{"current old prerelease", "v0.0.3-beta", "v0.0.4", "arm64", true},
		{"build ignored", "v0.0.4+local.123", "v0.0.4+release.456", "arm64", false},
		{"prerelease and build", "0.0.4-rc.1+local", "0.0.4", "arm64", true},
		{"large component", "999999999999999999999999999.0.0", "1000000000000000000000000000.0.0", "arm64", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := serveJSON(t, releaseJSON(tc.latest, tc.arch))
			got, err := Check(t.Context(), srv.Client(), srv.URL, tc.current, tc.arch)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.update {
				if got != nil {
					t.Fatalf("expected no update, got %+v", got)
				}
				return
			}
			wantURL := "https://github.com/yuluo-yx/mory/releases/download/" + tc.latest + "/mory-" + strings.TrimPrefix(tc.latest, "v") + "-macos-" + tc.arch + ".dmg"
			if got == nil || got.Version != tc.latest || got.DownloadURL != wantURL {
				t.Fatalf("unexpected release: %+v", got)
			}
		})
	}
}

func TestCheckInvalidResponses(t *testing.T) {
	for _, tc := range []struct {
		name, body, wantError string
	}{
		{"empty", "", "decode release response"},
		{"html", "<html>error</html>", "decode release response"},
		{"truncated", `{"tag_name":`, "decode release response"},
		{"array", `[]`, "decode release response"},
		{"wrong type", `{"tag_name":4}`, "decode release response"},
		{"wrong flag type", `{"tag_name":"v0.0.4","draft":"false"}`, "decode release response"},
		{"trailing document", releaseJSON("v0.0.4", "arm64") + `{}`, "decode release response"},
		{"null", `null`, "invalid release tag"},
		{"missing tag", `{}`, "invalid release tag"},
		{"invalid tag", `{"tag_name":"latest"}`, "invalid release tag"},
		{"unflagged prerelease", releaseJSON("v0.0.4-rc.1", "arm64"), "not a stable version"},
		{"draft", `{"tag_name":"v0.0.4","draft":true}`, ""},
		{"prerelease", `{"tag_name":"v0.0.5-rc.1","prerelease":true}`, ""},
		{"missing assets", `{"tag_name":"v0.0.4"}`, `missing asset "mory-0.0.4-macos-arm64.dmg"`},
		{"empty assets", `{"tag_name":"v0.0.4","assets":[]}`, "check the release assets for arm64"},
		{"wrong architecture", releaseJSON("v0.0.4", "amd64"), "missing asset"},
		{"oversize", strings.Repeat(" ", maxResponseSize+1), "response exceeds"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := serveJSON(t, tc.body)
			got, err := Check(t.Context(), srv.Client(), srv.URL, "v0.0.3", "arm64")
			if got != nil {
				t.Fatalf("expected no release, got %+v", got)
			}
			if tc.wantError == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("expected %q error, got %v", tc.wantError, err)
			}
		})
	}
}

func TestAssetMatching(t *testing.T) {
	valid := "https://github.com/yuluo-yx/mory/releases/download/v0.0.4/mory-0.0.4-macos-arm64.dmg"
	for _, tc := range []struct {
		name, download string
	}{
		{"empty", ""},
		{"http", strings.Replace(valid, "https:", "http:", 1)},
		{"different host", strings.Replace(valid, "github.com", "example.com", 1)},
		{"host suffix", strings.Replace(valid, "github.com", "github.com.example.com", 1)},
		{"credentials", strings.Replace(valid, "https://", "https://user@", 1)},
		{"port", strings.Replace(valid, "github.com", "github.com:443", 1)},
		{"other repository", strings.Replace(valid, "yuluo-yx/mory", "other/mory", 1)},
		{"other tag", strings.Replace(valid, "/v0.0.4/", "/v0.0.5/", 1)},
		{"other filename", strings.Replace(valid, "arm64.dmg", "amd64.dmg", 1)},
		{"query", valid + "?redirect=1"},
		{"fragment", valid + "#fragment"},
		{"encoded slash", strings.Replace(valid, "/v0.0.4/", "/v0.0.4%2F", 1)},
		{"invalid URL", "://bad"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := strings.Replace(releaseJSON("v0.0.4", "arm64"), valid, tc.download, 1)
			srv := serveJSON(t, body)
			got, err := Check(t.Context(), srv.Client(), srv.URL, "v0.0.3", "arm64")
			if got != nil || err == nil || !strings.Contains(err.Error(), "official HTTPS GitHub") {
				t.Fatalf("unexpected result: %+v, %v", got, err)
			}
		})
	}
	for _, tc := range []struct {
		name, assets, wantError string
	}{
		{"duplicate", fmt.Sprintf(`{"name":"mory-0.0.4-macos-arm64.dmg","browser_download_url":%q},{"name":"mory-0.0.4-macos-arm64.dmg","browser_download_url":%q}`, valid, valid), "duplicate asset"},
		{"unrelated assets ignored", fmt.Sprintf(`{"name":"mory-0.0.4-macos-amd64.dmg","browser_download_url":"https://example.com/bad"},{"name":"mory-0.0.4-macos-arm64.dmg","browser_download_url":%q},{"name":"checksums.txt"}`, valid), ""},
		{"prefixed asset rejected", fmt.Sprintf(`{"name":"prefix-mory-0.0.4-macos-arm64.dmg","browser_download_url":%q}`, valid), "missing asset"},
		{"suffix asset rejected", fmt.Sprintf(`{"name":"mory-0.0.4-macos-arm64.dmg.sig","browser_download_url":%q}`, valid), "missing asset"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := serveJSON(t, `{"tag_name":"v0.0.4","assets":[`+tc.assets+`]}`)
			got, err := Check(t.Context(), srv.Client(), srv.URL, "0.0.3", "arm64")
			if tc.wantError == "" {
				if err != nil || got == nil || got.DownloadURL != valid {
					t.Fatalf("unexpected result: %+v, %v", got, err)
				}
			} else if got != nil || err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("expected %q, got %+v, %v", tc.wantError, got, err)
			}
		})
	}
}

func TestInvalidInputs(t *testing.T) {
	for _, value := range []string{"", "dev", "v1", "1.2", "1.2.3.4", "vv1.2.3", "1.02.3", "01.2.3", "1.2.03", "-1.2.3", "1.2.x", "1.2.3-", "1.2.3+", "1.2.3-01", "1.2.3-alpha..1", "1.2.3+abc..def", "1.2.3+abc+def", "1.2.3-α", "1.2.3+abc_1", " 1.2.3", "1.2.3\n", ".2.3"} {
		t.Run(value, func(t *testing.T) {
			got, err := Check(t.Context(), nil, "", value, "arm64")
			if got != nil || err == nil || !strings.Contains(err.Error(), "invalid current version") {
				t.Fatalf("expected invalid version: %+v, %v", got, err)
			}
			body, _ := json.Marshal(map[string]any{"tag_name": value})
			srv := serveJSON(t, string(body))
			got, err = Check(t.Context(), srv.Client(), srv.URL, "0.0.1", "arm64")
			if got != nil || err == nil || !strings.Contains(err.Error(), "invalid release tag") {
				t.Fatalf("expected invalid release tag: %+v, %v", got, err)
			}
		})
	}
	for _, arch := range []string{"", "ARM64", "x86_64", "386"} {
		if _, err := Check(t.Context(), nil, "", "0.0.3", arch); err == nil || !strings.Contains(err.Error(), "unsupported architecture") {
			t.Fatalf("expected architecture error for %q, got %v", arch, err)
		}
	}
	if _, err := Check(t.Context(), nil, "://bad", "0.0.3", "arm64"); err == nil || !strings.Contains(err.Error(), "create release request") {
		t.Fatalf("expected request error, got %v", err)
	}
}

func TestValidVersionIdentifiers(t *testing.T) {
	for _, value := range []string{"1.2.3-alpha.1", "v1.2.3-0", "1.2.3-01a", "1.2.3-A-Z.9+build.01", "1.2.3+001", "1.2.3--"} {
		if _, err := parseVersion(value); err != nil {
			t.Errorf("valid version %q rejected: %v", value, err)
		}
	}
}

func TestHTTPStatusAndRetries(t *testing.T) {
	for _, tc := range []struct {
		name       string
		status     int
		retryAfter string
		persistent bool
		wantWait   time.Duration
	}{
		{"not found", 404, "", false, 0},
		{"forbidden", 403, "", false, 0},
		{"unauthorized", 401, "", false, 0},
		{"no content", 204, "", false, 0},
		{"server error", 500, "", false, 2 * time.Second},
		{"bad gateway", 502, "", false, 2 * time.Second},
		{"unavailable", 503, "", false, 2 * time.Second},
		{"persistent server error", 503, "", true, 2 * time.Second},
		{"rate limited", 429, "7", false, 7 * time.Second},
		{"rate limit zero", 429, "0", false, 0},
		{"rate limit default", 429, "", false, 20 * time.Second},
		{"rate limit invalid", 429, "invalid", false, 20 * time.Second},
		{"persistent rate limit", 429, "5", true, 5 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				if n == 1 || tc.persistent {
					w.Header().Set("Retry-After", tc.retryAfter)
					w.WriteHeader(tc.status)
					return
				}
				fmt.Fprint(w, releaseJSON("v0.0.4", "arm64"))
			}))
			defer srv.Close()
			waits := 0
			wait := func(ctx context.Context, delay time.Duration) error {
				waits++
				if delay != tc.wantWait {
					t.Errorf("expected wait %s, got %s", tc.wantWait, delay)
				}
				return nil
			}
			got, err := check(t.Context(), srv.Client(), srv.URL, "0.0.3", "arm64", wait)
			retryable := tc.status == 429 || tc.status >= 500
			wantCalls := int32(1)
			wantWaits := 0
			if retryable {
				wantCalls, wantWaits = 2, 1
			}
			if calls.Load() != wantCalls || waits != wantWaits {
				t.Fatalf("requests=%d waits=%d, expected %d/%d", calls.Load(), waits, wantCalls, wantWaits)
			}
			if retryable && !tc.persistent {
				if err != nil || got == nil {
					t.Fatalf("expected retry success, got %+v, %v", got, err)
				}
			} else if got != nil || err == nil || !strings.Contains(err.Error(), fmt.Sprintf("HTTP %d", tc.status)) {
				t.Fatalf("expected HTTP %d error, got %+v, %v", tc.status, got, err)
			}
		})
	}
}

func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		value string
		want  time.Duration
	}{
		{"", 20 * time.Second}, {"invalid", 20 * time.Second}, {"-1", 20 * time.Second},
		{"0", 0}, {" 15 ", 15 * time.Second}, {"1.5", 20 * time.Second},
		{"999999999999999999999999999999", 20 * time.Second}, {"9223372036854775807", 20 * time.Second},
		{now.Add(30 * time.Second).Format(http.TimeFormat), 30 * time.Second},
		{now.Add(-time.Second).Format(http.TimeFormat), 0}, {now.Format(http.TimeFormat), 0},
	} {
		if got := retryAfter(tc.value, now); got != tc.want {
			t.Errorf("retryAfter(%q) = %s, want %s", tc.value, got, tc.want)
		}
	}
	var calls atomic.Int32
	future := time.Now().Add(time.Minute).UTC().Truncate(time.Second)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", future.Format(http.TimeFormat))
			w.WriteHeader(429)
			return
		}
		fmt.Fprint(w, releaseJSON("v0.0.4", "arm64"))
	}))
	defer srv.Close()
	wait := func(ctx context.Context, delay time.Duration) error {
		if delay <= 0 || delay > time.Minute {
			t.Errorf("unexpected HTTP-date wait: %s", delay)
		}
		return nil
	}
	if got, err := check(t.Context(), srv.Client(), srv.URL, "0.0.3", "arm64", wait); err != nil || got == nil || calls.Load() != 2 {
		t.Fatalf("unexpected result: %+v, %v, requests=%d", got, err, calls.Load())
	}
}

func TestCancellation(t *testing.T) {
	t.Run("before request", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := Check(ctx, nil, "", "0.0.3", "arm64"); !errors.Is(err, context.Canceled) {
			t.Fatalf("expected canceled, got %v", err)
		}
	})
	t.Run("during request", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			cancel()
			<-r.Context().Done()
		}))
		defer srv.Close()
		if _, err := Check(ctx, srv.Client(), srv.URL, "0.0.3", "arm64"); !errors.Is(err, context.Canceled) || calls.Load() != 1 {
			t.Fatalf("expected one canceled request, got %v, requests=%d", err, calls.Load())
		}
	})
	t.Run("during backoff", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.WriteHeader(429)
		}))
		defer srv.Close()
		wait := func(ctx context.Context, delay time.Duration) error {
			cancel()
			return waitContext(ctx, delay)
		}
		if _, err := check(ctx, srv.Client(), srv.URL, "0.0.3", "arm64", wait); !errors.Is(err, context.Canceled) || calls.Load() != 1 {
			t.Fatalf("expected canceled backoff, got %v, requests=%d", err, calls.Load())
		}
	})
	t.Run("deadline", func(t *testing.T) {
		ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
		defer cancel()
		if _, err := Check(ctx, nil, "", "0.0.3", "arm64"); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected deadline error, got %v", err)
		}
	})
	t.Run("timer completes", func(t *testing.T) {
		if err := waitContext(t.Context(), 0); err != nil {
			t.Fatal(err)
		}
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDefaults(t *testing.T) {
	original := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = original })
	calls := 0
	http.DefaultClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != DefaultEndpoint {
			t.Errorf("unexpected endpoint: %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(releaseJSON("v0.0.4", "arm64"))), Header: make(http.Header)}, nil
	})}
	got, err := Check(t.Context(), nil, "", "0.0.3", "arm64")
	if err != nil || got == nil || calls != 1 {
		t.Fatalf("unexpected default result: %+v, %v, calls=%d", got, err, calls)
	}
}

func TestClientTimeoutRetry(t *testing.T) {
	for _, persistent := range []bool{false, true} {
		t.Run(fmt.Sprintf("persistent=%v", persistent), func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 || persistent {
					<-r.Context().Done()
					return
				}
				fmt.Fprint(w, releaseJSON("v0.0.4", "arm64"))
			}))
			defer srv.Close()
			client := srv.Client()
			client.Timeout = 100 * time.Millisecond
			waits := 0
			wait := func(ctx context.Context, delay time.Duration) error {
				waits++
				if delay != 2*time.Second {
					t.Errorf("unexpected timeout delay: %s", delay)
				}
				return nil
			}
			got, err := check(t.Context(), client, srv.URL, "0.0.3", "arm64", wait)
			if waits != 1 || calls.Load() != 2 {
				t.Fatalf("expected one retry: waits=%d requests=%d", waits, calls.Load())
			}
			if persistent {
				var timeout interface{ Timeout() bool }
				if got != nil || !errors.As(err, &timeout) || !timeout.Timeout() {
					t.Fatalf("expected timeout, got %+v, %v", got, err)
				}
			} else if got == nil || err != nil {
				t.Fatalf("expected retry success, got %+v, %v", got, err)
			}
		})
	}
}

func TestBodyTimeoutRetry(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(200)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		fmt.Fprint(w, releaseJSON("v0.0.4", "arm64"))
	}))
	defer srv.Close()
	client := srv.Client()
	client.Timeout = 100 * time.Millisecond
	waits := 0
	got, err := check(t.Context(), client, srv.URL, "0.0.3", "arm64", func(ctx context.Context, delay time.Duration) error {
		waits++
		if delay != 2*time.Second {
			t.Errorf("unexpected body timeout delay: %s", delay)
		}
		return nil
	})
	if got == nil || err != nil || calls.Load() != 2 || waits != 1 {
		t.Fatalf("unexpected body retry result: %+v, %v, requests=%d, waits=%d", got, err, calls.Load(), waits)
	}
}

func TestNonRetryableTransportErrors(t *testing.T) {
	for _, bodyError := range []bool{false, true} {
		t.Run(fmt.Sprintf("body=%v", bodyError), func(t *testing.T) {
			calls := 0
			sentinel := errors.New("connection interrupted")
			client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if bodyError {
					return &http.Response{StatusCode: 200, Body: failingBody{sentinel}}, nil
				}
				return nil, sentinel
			})}
			got, err := check(t.Context(), client, "https://example.com", "0.0.3", "arm64", func(context.Context, time.Duration) error {
				t.Fatal("non-timeout errors must not be retried")
				return nil
			})
			if got != nil || !errors.Is(err, sentinel) || calls != 1 {
				t.Fatalf("unexpected transport error: %+v, %v, calls=%d", got, err, calls)
			}
		})
	}
}

type failingBody struct{ err error }

func (b failingBody) Read([]byte) (int, error) { return 0, b.err }
func (b failingBody) Close() error             { return nil }
