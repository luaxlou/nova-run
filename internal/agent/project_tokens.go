package agent

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/luaxlou/glow-ops/internal/deploy"
	"github.com/luaxlou/glow-ops/pkg/api"
)

type issueProjectToken struct {
	Name   string   `json:"name"`
	Apps   []string `json:"apps,omitempty"`
	Deploy bool     `json:"deploy,omitempty"`
}

func (p *ProjectAuthorization) handleTokens(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/v1/project-tokens/"), "/")
	if len(parts) > 2 || deploy.ValidateAppName(parts[0]) != nil ||
		(len(parts) == 2 && deploy.ValidateAppName(parts[1]) != nil) {
		api.RenderJSONError(w, http.StatusBadRequest, "invalid project or token name")
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	config := projectAuthConfig{Projects: slices.Clone(p.config.Projects)}
	index := slices.IndexFunc(config.Projects, func(project projectGrantConfig) bool { return project.Name == parts[0] })
	switch {
	case r.Method == http.MethodGet && len(parts) == 1:
		if index < 0 {
			api.RenderJSONError(w, http.StatusNotFound, "project not found")
			return
		}
		project := config.Projects[index]
		names := make([]string, 0, len(project.Tokens)+1)
		if project.TokenSHA256 != "" {
			names = append(names, "legacy")
		}
		for _, token := range project.Tokens {
			names = append(names, token.Name)
		}
		slices.Sort(names)
		api.RenderJSON(w, api.Response{Success: true, Data: map[string]any{
			"names": names, "apps": project.Apps, "deploy": project.Deploy,
		}})
	case r.Method == http.MethodPost && len(parts) == 1:
		p.issueToken(w, r, config, index, parts[0])
	case r.Method == http.MethodDelete && len(parts) == 2:
		p.revokeToken(w, config, index, parts[1])
	default:
		api.RenderJSONError(w, http.StatusMethodNotAllowed, "unsupported method")
	}
}

func (p *ProjectAuthorization) issueToken(w http.ResponseWriter, r *http.Request, config projectAuthConfig, index int, projectName string) {
	var input issueProjectToken
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF ||
		deploy.ValidateAppName(input.Name) != nil || input.Name == "legacy" {
		api.RenderJSONError(w, http.StatusBadRequest, "invalid token request or reserved name")
		return
	}
	if index < 0 {
		if len(input.Apps) == 0 {
			api.RenderJSONError(w, http.StatusBadRequest, "a new project requires an app scope")
			return
		}
		index = len(config.Projects)
		config.Projects = append(config.Projects, projectGrantConfig{Name: projectName, Apps: input.Apps, Deploy: input.Deploy})
	} else if input.Apps != nil || input.Deploy {
		api.RenderJSONError(w, http.StatusBadRequest, "token issuance cannot change an existing project's scope")
		return
	}
	project := &config.Projects[index]
	if slices.ContainsFunc(project.Tokens, func(token projectTokenConfig) bool { return token.Name == input.Name }) {
		api.RenderJSONError(w, http.StatusConflict, "token name already exists in project")
		return
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		api.RenderJSONError(w, http.StatusInternalServerError, "could not generate a token")
		return
	}
	token := hex.EncodeToString(random[:])
	project.Tokens = append(slices.Clone(project.Tokens), projectTokenConfig{
		Name: input.Name, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(token))),
	})
	if p.saveTokens(w, config) {
		api.RenderJSON(w, api.Response{Success: true, Data: map[string]string{"name": input.Name, "token": token}})
	}
}

func (p *ProjectAuthorization) revokeToken(w http.ResponseWriter, config projectAuthConfig, index int, name string) {
	if index >= 0 {
		project := &config.Projects[index]
		if name == "legacy" && project.TokenSHA256 != "" {
			project.TokenSHA256 = ""
		} else if token := slices.IndexFunc(project.Tokens, func(t projectTokenConfig) bool { return t.Name == name }); token >= 0 {
			project.Tokens = slices.Delete(slices.Clone(project.Tokens), token, token+1)
		} else {
			api.RenderJSONError(w, http.StatusNotFound, "token not found")
			return
		}
		if p.saveTokens(w, config) {
			api.RenderJSON(w, api.Response{Success: true, Message: "token revoked"})
		}
		return
	}
	api.RenderJSONError(w, http.StatusNotFound, "project not found")
}

func (p *ProjectAuthorization) saveTokens(w http.ResponseWriter, config projectAuthConfig) bool {
	policy, err := validateProjectAuthorization(config)
	if err != nil {
		api.RenderJSONError(w, http.StatusBadRequest, err.Error())
		return false
	}
	if err := writeProjectAuthorization(p.path, config); err != nil {
		api.RenderJSONError(w, http.StatusInternalServerError, "could not persist project authorization")
		return false
	}
	p.config, p.projects = policy.config, policy.projects
	return true
}

func writeProjectAuthorization(path string, config projectAuthConfig) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".project-auth-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(config); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
