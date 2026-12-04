package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTokenLoadPersistsPrivateTargetWithoutPrintingCredential(t *testing.T) {
	const token = "nova-abc_123"
	fixture := t.TempDir()
	config := filepath.Join(fixture, "private", "client.env")
	t.Setenv("NOVA_CLIENT_ENV", config)
	t.Setenv("NOVA_ENDPOINT", "")
	t.Setenv("NOVA_AGENT_ENDPOINT", "")
	t.Setenv("NOVA_TOKEN", "")
	t.Setenv("NOVA_AGENT_TOKEN", "")
	file := filepath.Join(fixture, "token")
	if err := os.WriteFile(file, []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := runTokenLoad([]string{file, "--url", "https://nova.example"}, &output); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), token) {
		t.Fatal("output contained token")
	}
	for _, invalid := range []string{"two tokens", "$(unexpected)", "one\ntwo"} {
		if err := os.WriteFile(file, []byte(invalid), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := runTokenLoad([]string{file}, &output); err == nil {
			t.Fatal("accepted invalid token")
		}
	}
	if err := runTokenLoad([]string{file, "--url", "http://remote.example"}, &output); err == nil {
		t.Fatal("accepted plaintext remote")
	}
	endpoint, credential, err := readRuntimeConfigFromFile(config)
	if err != nil || endpoint != "https://nova.example" || credential != token {
		t.Fatal("did not preserve imported credential")
	}
	if info, err := os.Stat(config); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal("unsafe file permissions")
	}
}
