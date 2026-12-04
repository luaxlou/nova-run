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
		return fmt.Errorf("usage: nova token load <file> [--url <agent-url>]")
	}
	flags := flag.NewFlagSet("token load", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	override := flags.String("url", "", "Nova Agent origin")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("usage: nova token load <file> [--url <agent-url>]")
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	configPath := runtimeConfigPath(home)
	endpoint := *override
	if endpoint == "" {
		endpoint = firstEnv("NOVA_ENDPOINT", "NOVA_AGENT_ENDPOINT")
	}
	if endpoint == "" {
		endpoint, _, err = readRuntimeConfigFromFile(configPath)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if !endpointText.MatchString(endpoint) {
		return fmt.Errorf("provide a Nova Agent origin with --url")
	}
	if err := client.ValidateTokenEndpoint(endpoint); err != nil {
		return err
	}
	origin, err := url.Parse(endpoint)
	if err != nil {
		return err
	}

	info, err := os.Stat(args[0])
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > 4096 {
		return fmt.Errorf("token file must be a regular text file of up to 4096 bytes")
	}
	file, err := os.Open(args[0])
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 4097))
	if err != nil {
		return err
	}
	token := strings.TrimSpace(string(data))
	if len(data) > 4096 || !fileToken.MatchString(token) {
		return fmt.Errorf("token file must contain exactly one bearer token")
	}
	if err := writeConfig(configPath, origin.Scheme+"://"+origin.Host, token); err != nil {
		return err
	}
	if firstEnv("NOVA_TOKEN", "NOVA_AGENT_TOKEN") != "" {
		fmt.Fprintln(out, "Token saved. An environment token still takes precedence in this shell.")
		return nil
	}
	_, err = fmt.Fprintln(out, "Token saved to the active Nova target.")
	return err
}
