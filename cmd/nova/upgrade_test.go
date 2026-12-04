package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type releaseMock func(*http.Request) (*http.Response, error)

func (mock releaseMock) RoundTrip(request *http.Request) (*http.Response, error) {
	return mock(request)
}

func TestUpgradeReplacesCLIOnlyAfterVerifyingAsset(t *testing.T) {
	const name = "nova-darwin-arm64"
	const stable = "v0.2.19"
	original, replacement := "installed binary", "official release binary"
	for _, test := range []struct {
		name, current, payload string
		success                bool
		installed              string
		downloads              int
	}{
		{"upgrade", "0.2.18", replacement, true, replacement, 1},
		{"invalid digest", "0.2.18", strings.Repeat("x", len(replacement)), false, original, 1},
		{"already installed", "0.2.19", replacement, true, original, 0},
		{"already newer", "0.2.100", replacement, true, original, 0},
		{"newer preview", "0.2.20-dev", replacement, true, original, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			target := filepath.Join(t.TempDir(), "nova")
			if err := os.WriteFile(target, []byte(original), 0o755); err != nil {
				t.Fatal(err)
			}
			location := novaReleases + "latest"
			asset := upgradeAsset{
				Name: name, URL: "https://github.com/luaxlou/nova-run/releases/download/" + stable + "/" + name,
				Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(replacement))), Size: int64(len(replacement)),
			}
			metadata, err := json.Marshal(upgradeRelease{Tag: stable, Assets: []upgradeAsset{asset}})
			if err != nil {
				t.Fatal(err)
			}
			requests := 0
			client := &http.Client{Transport: releaseMock(func(request *http.Request) (*http.Response, error) {
				var body io.Reader
				switch request.URL.String() {
				case location:
					body = bytes.NewReader(metadata)
				case asset.URL:
					requests++
					body = strings.NewReader(test.payload)
				default:
					t.Fatalf("unexpected request: %s", request.URL.Host)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(body)}, nil
			})}
			err = upgradeCLI(context.Background(), client, location, "", test.current, name, target, io.Discard)
			if test.success != (err == nil) || requests != test.downloads {
				t.Fatalf("result %v, downloads %d", err, requests)
			}
			content, err := os.ReadFile(target)
			if err != nil || string(content) != test.installed {
				t.Fatal("unexpected installed binary")
			}
		})
	}
}
