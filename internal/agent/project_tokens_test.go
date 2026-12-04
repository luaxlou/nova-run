package agent

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNamedProjectTokensAreManagedByOperatorAndPersisted(t *testing.T) {
	operator := "operator"
	path := filepath.Join(t.TempDir(), "project-auth.json")
	data := fmt.Sprintf(`{"projects":[{"name":"reno-fin","tokenSha256":"%x","apps":["reno-fin-web"]}]}`, sha256.Sum256([]byte("old-token")))
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	policy, err := LoadProjectAuthorization(path, operator)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "reno-fin-web"), 0o700); err != nil {
		t.Fatal(err)
	}
	server := &Server{AppRoot: root, Token: &operator, ProjectAuth: policy}
	handler := server.Handler()
	request := func(method, path, bearer, body string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s returned %d, want %d", method, path, w.Code, want)
		}
		return w.Body.String()
	}
	const endpoint = "/v1/project-tokens/reno-fin"
	request("GET", endpoint, "old-token", "", 401)
	request("POST", endpoint, "old-token", `{"name":"runner"}`, 401)
	request("POST", endpoint, operator, `{"name":"legacy"}`, 400)
	request("POST", endpoint, operator, `{"name":"runner","apps":["other-api"]}`, 400)
	body := request("POST", endpoint, operator, `{"name":"runner"}`, 200)
	var issued struct{ Data struct{ Token string } }
	if err := json.Unmarshal([]byte(body), &issued); err != nil || len(issued.Data.Token) != 64 {
		t.Fatal("issuance did not return a token")
	}
	token := issued.Data.Token
	request("POST", endpoint, operator, `{"name":"runner"}`, 409)
	list := request("GET", endpoint, operator, "", 200)
	if !strings.Contains(list, `"names":["legacy","runner"]`) || strings.Contains(list, token) {
		t.Fatal("list did not safely return the names")
	}
	request("GET", "/v1/apps/reno-fin-web/status", token, "", 200)
	request("GET", "/v1/apps/other-api/status", token, "", 404)
	request("DELETE", endpoint+"/legacy", operator, "", 200)
	request("GET", "/v1/apps", "old-token", "", 401)
	persisted, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(persisted), token) {
		t.Fatal("token storage did not contain only a digest")
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal("token store is not private")
	}
	server.ProjectAuth, err = LoadProjectAuthorization(path, operator)
	if err != nil {
		t.Fatal(err)
	}
	handler = server.Handler()
	request("GET", "/v1/apps/reno-fin-web/status", token, "", 200)
	request("DELETE", endpoint+"/runner", operator, "", 200)
	request("GET", "/v1/apps", token, "", 401)
	request("POST", "/v1/project-tokens/overlap", operator, `{"name":"runner","apps":["reno-fin-web"]}`, 400)
	request("POST", "/v1/project-tokens/new", operator, `{"name":"runner","apps":["new-api"],"deploy":true}`, 200)
	request("DELETE", "/v1/project-tokens/new/runner", operator, "", 200)
	request("GET", "/v1/project-tokens/new", operator, "", 200)
}
