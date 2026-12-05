package app

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type offlineImageTransport struct{}

func (offlineImageTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("offline")
}

func TestWelcomeImagesSurviveResourceRelocation(t *testing.T) {
	a := testApp(t)
	if err := a.ensureWelcomeAsset(); err != nil {
		t.Fatal(err)
	}
	previous := remoteImageClient
	remoteImageClient = &http.Client{Transport: offlineImageTransport{}}
	t.Cleanup(func() { remoteImageClient = previous })
	for _, raw := range []string{
		welcomeImageURL,
		"https://raw.githubusercontent.com/yuluo-yx/mory/main/resources/icon.png",
	} {
		if image, err := a.loadPreviewImage(raw); err != nil || image == nil {
			t.Fatalf("welcome image lost its local fallback: %s: %v", raw, err)
		}
	}
	if _, err := a.loadPreviewImage("https://example.com/unrelated.png"); err == nil {
		t.Fatal("an unrelated image incorrectly used the welcome fallback")
	}
}

func TestFetchRemoteImage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(iconPNG)
	}))
	defer server.Close()

	data, contentType, err := fetchRemoteImage(server.URL + "/icon.png")
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "image/png" || !bytes.Equal(data, iconPNG) {
		t.Fatalf("unexpected remote image response: type=%q bytes=%d", contentType, len(data))
	}
	if _, _, err := fetchRemoteImage(server.URL + "/missing"); err == nil {
		t.Fatal("missing remote image was accepted")
	}
	if isRemoteImageURL("assets/icon.png") || !isRemoteImageURL(server.URL+"/icon.png") {
		t.Fatal("remote image URL detection failed")
	}
}
