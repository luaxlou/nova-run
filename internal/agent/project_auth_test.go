package agent

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/luaxlou/glow-ops/internal/deploy"
)

func TestProjectAuthorization(t *testing.T) {
	operator := "operator"
	const renoToken = "reno-token"
	const otherToken = "other-token"
	config := fmt.Sprintf(`{"projects":[
		{"name":"reno-fin","tokenSha256":"%x","apps":["reno-fin-api","reno-fin-web"]},
		{"name":"other","tokenSha256":"%x","apps":["other-api"]}
	]}`, sha256.Sum256([]byte(renoToken)), sha256.Sum256([]byte(otherToken)))
	path := filepath.Join(t.TempDir(), "projects.json")
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	policy, err := LoadProjectAuthorization(path, operator)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	for _, app := range []string{"reno-fin-api", "reno-fin-web", "other-api", "unassigned"} {
		if err := os.Mkdir(filepath.Join(root, app), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	handler := (&Server{AppRoot: root, Token: &operator, ProjectAuth: policy}).Handler()
	request := func(method, path, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}

	for _, tc := range []struct {
		token string
		want  string
	}{
		{renoToken, `["reno-fin-api","reno-fin-web"]`},
		{otherToken, `["other-api"]`},
		{operator, `["other-api","reno-fin-api","reno-fin-web","unassigned"]`},
	} {
		w := request(http.MethodGet, "/v1/apps", tc.token)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), tc.want) {
			t.Fatalf("list expected %s, got %d %s", tc.want, w.Code, w.Body)
		}
	}
	for _, tc := range []struct {
		method, path, token string
		status              int
	}{
		{"GET", "/v1/apps", "", 401},
		{"GET", "/v1/apps", "invalid", 401},
		{"GET", "/v1/apps/reno-fin-api/status", renoToken, 200},
		{"POST", "/v1/apps/reno-fin-api/start", renoToken, 400},
		{"GET", "/v1/apps/other-api/status", renoToken, 404},
		{"GET", "/v1/apps/other-api/logs?follow=true", renoToken, 404},
		{"POST", "/v1/apps/other-api/start", renoToken, 404},
		{"POST", "/v1/apps/other-api/stop", renoToken, 404},
		{"POST", "/v1/apps/other-api/restart", renoToken, 404},
		{"PUT", "/v1/apps/other-api", renoToken, 404},
		{"DELETE", "/v1/apps/other-api", renoToken, 404},
		{"GET", "/v1/apps/unassigned/status", renoToken, 404},
		{"GET", "/v1/apps/reno-fin-api/status", otherToken, 404},
		{"PUT", "/v1/apps/reno-fin-api", renoToken, 403},
		{"DELETE", "/v1/apps/reno-fin-api", renoToken, 403},
		{"PUT", "/v1/apps/reno-fin-api", operator, 400},
	} {
		w := request(tc.method, tc.path, tc.token)
		if w.Code != tc.status {
			t.Errorf("%s %s expected %d, got %d %s", tc.method, tc.path, tc.status, w.Code, w.Body)
		}
	}
}

func TestProjectAuthorizationRejectsUnsafeConfig(t *testing.T) {
	digest := sha256.Sum256([]byte("operator"))
	path := filepath.Join(t.TempDir(), "projects.json")
	config := fmt.Sprintf(`{"projects":[{"name":"valid","tokenSha256":"%x","apps":["api"]}]}`, digest)
	if err := os.WriteFile(path, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadProjectAuthorization(path, "different"); err == nil {
		t.Fatal("accepted file with group or other permissions")
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadProjectAuthorization(path, "operator"); err == nil {
		t.Fatal("accepted project token shared with operator")
	}
	for _, malformed := range []string{
		`{}`, `{"projects":null}`, config + config,
		strings.Replace(config, `["api"]`, `["api","api"]`, 1),
		strings.Replace(config, `["api"]`, `["../api"]`, 1),
		strings.Replace(config, `["api"]`, `[]`, 1),
		strings.Replace(config, `"tokenSha256"`, `"token"`, 1),
	} {
		if _, err := decodeProjectAuthorization(strings.NewReader(malformed)); err == nil {
			t.Errorf("accepted invalid authorization configuration")
		}
	}
}

func TestProjectDeploymentRequiresIsolatedUnit(t *testing.T) {
	operator := "operator"
	const token = "project-token"
	config := fmt.Sprintf(`{"projects":[{"name":"reno-fin","tokenSha256":"%x","apps":["api"],"deploy":true}]}`, sha256.Sum256([]byte(token)))
	policy, err := decodeProjectAuthorization(strings.NewReader(config))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	archive := deployArchive(t, root, true, "project-service")
	server := &Server{AppRoot: root, Token: &operator, ProjectAuth: policy}
	allowed := false
	checks := 0
	activations := 0
	server.checkProjectDeploy = func(_ context.Context, name string) error {
		checks++
		if name != "api" {
			t.Fatalf("inspected another project's unit: %s", name)
		}
		if !allowed {
			return errors.New("unsafe unit")
		}
		return nil
	}
	server.restartService = func(name string) error {
		activations++
		if name != "api" {
			t.Fatalf("activated another project's app: %s", name)
		}
		return nil
	}
	handler := server.Handler()
	upload := func(app string, want int) {
		t.Helper()
		r := deployRequest(t, archive, "v1")
		r.URL.Path = "/v1/apps/" + app
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("upload %s: got %d %s, want %d", app, w.Code, w.Body, want)
		}
	}
	upload("other", http.StatusNotFound)
	upload("api", http.StatusForbidden)
	if _, err := os.Stat(filepath.Join(root, "api")); !os.IsNotExist(err) {
		t.Fatalf("rejected deployment changed app directory: %v", err)
	}
	allowed = true
	upload("api", http.StatusOK)
	version, ok, err := deploy.CurrentVersion(root, "api")
	if checks != 2 || activations != 1 || err != nil || !ok || version != "v1" {
		t.Fatalf("checks=%d activations=%d version=%q ok=%t err=%v", checks, activations, version, ok, err)
	}
}
