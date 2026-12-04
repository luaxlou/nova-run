package main

import (
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/luaxlou/glow-ops/internal/client"
)

var fileToken = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+=*$`)
var endpointText = regexp.MustCompile(`^https?://[A-Za-z0-9._:\-\[\]]+/?$`)

func runTokenLoad(args []string, out io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: nova token load <base64-or-file> [--url <agent-url>]")
	}
	flags := flag.NewFlagSet("token load", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	override := flags.String("url", "", "Nova Agent origin")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("usage: nova token load <base64-or-file> [--url <agent-url>]")
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	configPath := runtimeConfigPath(home)
	bundle, embedded, err := decodeTokenBundle(args[0])
	if err != nil {
		return err
	}
	endpoint, token := bundle.Endpoint, bundle.Token
	if embedded {
		if *override != "" {
			return fmt.Errorf("a token bundle already specifies its Agent address")
		}
	} else {
		endpoint, err = tokenFileEndpoint(configPath, *override)
		if err != nil {
			return err
		}
		token, err = readLoadTokenFile(args[0])
		if err != nil {
			return err
		}
	}
	origin, err := tokenAgentOrigin(endpoint)
	if err != nil {
		return err
	}
	if err := writeConfig(configPath, origin, token); err != nil {
		return err
	}
	if firstEnv("NOVA_TOKEN", "NOVA_AGENT_TOKEN", "NOVA_ENDPOINT", "NOVA_AGENT_ENDPOINT") != "" {
		_, err = fmt.Fprintln(out, "Token saved. Nova environment overrides still take precedence in this shell.")
		return err
	}
	if embedded {
		_, err = fmt.Fprintf(out, "Token %s/%s saved to the active Nova target.\n", bundle.Project, bundle.Name)
	} else {
		_, err = fmt.Fprintln(out, "Token saved to the active Nova target.")
	}
	return err
}

func tokenFileEndpoint(configPath, override string) (string, error) {
	if override != "" {
		return override, nil
	}
	if endpoint := firstEnv("NOVA_ENDPOINT", "NOVA_AGENT_ENDPOINT"); endpoint != "" {
		return endpoint, nil
	}
	endpoint, _, err := readRuntimeConfigFromFile(configPath)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return endpoint, nil
}

func tokenAgentOrigin(endpoint string) (string, error) {
	if !endpointText.MatchString(endpoint) {
		return "", fmt.Errorf("provide a Nova Agent origin with --url")
	}
	if err := client.ValidateTokenEndpoint(endpoint); err != nil {
		return "", err
	}
	origin, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("invalid Nova Agent origin")
	}
	return origin.Scheme + "://" + origin.Host, nil
}

func readLoadTokenFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("cannot read token file or recognize token bundle")
	}
	if !info.Mode().IsRegular() || info.Size() > 4096 {
		return "", fmt.Errorf("token file must be a regular text file of up to 4096 bytes")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("cannot open token file")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 4097))
	if err != nil {
		return "", fmt.Errorf("cannot read token file")
	}
	token := strings.TrimSpace(string(data))
	if len(data) > 4096 || !fileToken.MatchString(token) {
		return "", fmt.Errorf("token file must contain exactly one bearer token")
	}
	return token, nil
}
