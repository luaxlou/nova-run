package main

import (
	"bytes"
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/luaxlou/glow-ops/internal/agent"
	"github.com/luaxlou/glow-ops/internal/client"
)

func TestIssuedBundleLoadsCompleteTargetWithoutAdminSecret(t *testing.T) {
	const recipient = "https://nova.example.test"
	operator := "operator-secret"
	root := t.TempDir()
	auth := filepath.Join(root, "project-auth.json")
	if err := os.WriteFile(auth, []byte(`{"projects":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	policy, err := agent.LoadProjectAuthorization(auth, operator)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer((&agent.Server{AppRoot: root, Token: &operator, ProjectAuth: policy}).Handler())
	defer server.Close()
	var output bytes.Buffer
	admin := &client.Client{Endpoint: server.URL, Token: operator}
	args := []string{"create", "reno-fin", "runner", "--apps", "reno-fin-web", "--deploy", "--url", recipient}
	if err := runProjectTokens(context.Background(), admin, args, &output); err != nil {
		t.Fatal(err)
	}
	command := strings.Fields(output.String())
	if len(command) != 4 || strings.Join(command[:3], " ") != "nova token load" {
		t.Fatal("expected one copyable token load command")
	}
	bundle, embedded, err := decodeTokenBundle(command[3])
	if err != nil || !embedded || bundle.Project != "reno-fin" || bundle.Name != "runner" ||
		bundle.Endpoint != recipient || len(bundle.Token) != 64 || bundle.Token == operator {
		t.Fatal("unexpected import bundle")
	}
	config := filepath.Join(root, "private", "client.env")
	t.Setenv("NOVA_CLIENT_ENV", config)
	t.Setenv("NOVA_ENDPOINT", "https://another.example.test")
	t.Setenv("NOVA_TOKEN", "")
	t.Setenv("NOVA_AGENT_TOKEN", "")
	output.Reset()
	if err := runTokenLoad(command[3:], &output); err != nil {
		t.Fatal(err)
	}
	endpoint, token, err := readRuntimeConfigFromFile(config)
	if err != nil || endpoint != recipient || token != bundle.Token || strings.Contains(output.String(), bundle.Token) {
		t.Fatal("load did not persist the embedded target without printing the token")
	}
	if err := runTokenLoad([]string{command[3], "--url", "https://wrong.example.test"}, &output); err == nil {
		t.Fatal("load accepted an endpoint override for a bundle")
	}
}

func TestInsecureBundleDestinationDoesNotIssueToken(t *testing.T) {
	var output bytes.Buffer
	cli := &client.Client{Endpoint: "https://unreachable.example.test", Token: "operator"}
	err := runProjectTokens(context.Background(), cli, []string{
		"create", "reno-fin", "runner", "--url", "http://insecure.example.test",
	}, &output)
	if err == nil || !strings.Contains(err.Error(), "requires HTTPS") || output.Len() != 0 {
		t.Fatal("invalid destination was not rejected before issuance")
	}
}
