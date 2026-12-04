package agent

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/luaxlou/glow-ops/internal/deploy"
	"github.com/luaxlou/glow-ops/pkg/api"
)

type ProjectAuthorization struct {
	projects []projectGrant
}

type projectGrant struct {
	digest [sha256.Size]byte
	apps   map[string]struct{}
	deploy bool
}

type projectGrantConfig struct {
	Name        string   `json:"name"`
	TokenSHA256 string   `json:"tokenSha256"`
	Apps        []string `json:"apps"`
	Deploy      bool     `json:"deploy,omitempty"`
}

type projectGrantKey struct{}

func LoadProjectAuthorization(path, operatorToken string) (*ProjectAuthorization, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("project authorization file must be a regular file with owner-only permissions")
	}
	policy, err := decodeProjectAuthorization(file)
	if err != nil {
		return nil, err
	}
	operatorDigest := sha256.Sum256([]byte(operatorToken))
	for _, project := range policy.projects {
		if subtle.ConstantTimeCompare(project.digest[:], operatorDigest[:]) == 1 {
			return nil, fmt.Errorf("project token must differ from the operator token")
		}
	}
	return policy, nil
}

func decodeProjectAuthorization(reader io.Reader) (*ProjectAuthorization, error) {
	var config *struct {
		Projects []projectGrantConfig `json:"projects"`
	}
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil || config == nil || config.Projects == nil {
		return nil, fmt.Errorf("invalid project authorization JSON: expected a projects array")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("unexpected content after project authorization JSON")
	}

	policy := &ProjectAuthorization{}
	projects := map[string]bool{}
	appOwners := map[string]string{}
	tokens := map[[sha256.Size]byte]bool{}
	for _, entry := range config.Projects {
		if deploy.ValidateAppName(entry.Name) != nil || projects[entry.Name] {
			return nil, fmt.Errorf("invalid or duplicate project name")
		}
		projects[entry.Name] = true
		digest, err := hex.DecodeString(entry.TokenSHA256)
		if err != nil || len(digest) != sha256.Size {
			return nil, fmt.Errorf("invalid token digest for project %q", entry.Name)
		}
		grant := projectGrant{digest: [sha256.Size]byte(digest), apps: map[string]struct{}{}, deploy: entry.Deploy}
		if tokens[grant.digest] {
			return nil, fmt.Errorf("duplicate project token digest")
		}
		tokens[grant.digest] = true
		if len(entry.Apps) == 0 {
			return nil, fmt.Errorf("project %q must specify at least one app", entry.Name)
		}
		for _, app := range entry.Apps {
			if deploy.ValidateAppName(app) != nil {
				return nil, fmt.Errorf("invalid app name for project %q", entry.Name)
			}
			if owner, exists := appOwners[app]; exists {
				return nil, fmt.Errorf("duplicate app %q in projects %q and %q", app, owner, entry.Name)
			}
			appOwners[app] = entry.Name
			grant.apps[app] = struct{}{}
		}
		policy.projects = append(policy.projects, grant)
	}
	return policy, nil
}

func (p *ProjectAuthorization) protect(operatorToken string, next http.HandlerFunc) http.HandlerFunc {
	requireOperator := RequireToken(operatorToken)(next)
	return func(w http.ResponseWriter, r *http.Request) {
		if p != nil {
			token := ParseBearerToken(r)
			if token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(operatorToken)) != 1 {
				digest := sha256.Sum256([]byte(token))
				var match *projectGrant
				for i := range p.projects {
					if subtle.ConstantTimeCompare(digest[:], p.projects[i].digest[:]) == 1 {
						match = &p.projects[i]
					}
				}
				if match != nil {
					ctx := context.WithValue(r.Context(), projectGrantKey{}, match)
					next(w, r.WithContext(ctx))
					return
				}
			}
		}
		requireOperator(w, r)
	}
}

func projectGrantFor(r *http.Request) *projectGrant {
	grant, _ := r.Context().Value(projectGrantKey{}).(*projectGrant)
	return grant
}

func (g *projectGrant) allows(app string) bool {
	_, exists := g.apps[app]
	return exists
}

func (g *projectGrant) authorize(w http.ResponseWriter, method, app, operation string) bool {
	if !g.allows(app) {
		api.RenderJSONError(w, http.StatusNotFound, "app not found")
		return false
	}

	switch method {
	case http.MethodPut:
		if operation == "" && g.deploy {
			return true
		}
	case http.MethodGet:
		if operation == "status" || operation == "logs" {
			return true
		}
	case http.MethodPost:
		if operation == "start" || operation == "stop" || operation == "restart" {
			return true
		}
	}
	api.RenderJSONError(w, http.StatusForbidden, "operation requires an operator token")
	return false
}
