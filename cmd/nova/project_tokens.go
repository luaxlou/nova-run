package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/luaxlou/glow-ops/internal/client"
)

func runProjectTokens(ctx context.Context, cli *client.Client, args []string, out io.Writer) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: nova token load <file> | list|create|revoke <project> [name]")
	}
	project := args[1]
	switch args[0] {
	case "load":
		return runTokenLoad(args[1:], out)
	case "list":
		if len(args) != 2 {
			return fmt.Errorf("usage: nova token list <project>")
		}
		tokens, err := cli.ListProjectTokens(ctx, project)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(tokens)
	case "revoke":
		if len(args) != 3 {
			return fmt.Errorf("usage: nova token revoke <project> <name>")
		}
		if err := cli.RevokeProjectToken(ctx, project, args[2]); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "token revoked")
		return err
	case "create":
		if len(args) < 3 {
			return fmt.Errorf("usage: nova token create <project> <name> --out <new-file> [--apps api,web] [--deploy]")
		}
		flags := flag.NewFlagSet("token create", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		output := flags.String("out", "", "new private file for the token")
		scope := flags.String("apps", "", "comma-separated app names for a new project")
		deploy := flags.Bool("deploy", false, "allow scoped deploy for a new project")
		if err := flags.Parse(args[3:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *output == "" {
			return fmt.Errorf("token creation requires --out <new-file>")
		}
		var apps []string
		if *scope != "" {
			apps = strings.Split(*scope, ",")
		}
		return issueProjectTokenToFile(ctx, cli, out, project, args[2], *output, apps, *deploy)
	default:
		return fmt.Errorf("unknown token operation")
	}
}

func issueProjectTokenToFile(ctx context.Context, cli *client.Client, out io.Writer, project, name, path string, apps []string, deploy bool) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("create token file: %w", err)
	}
	saved := false
	defer func() {
		file.Close()
		if !saved {
			os.Remove(path)
		}
	}()
	token, err := cli.IssueProjectToken(ctx, project, name, apps, deploy)
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintln(file, token); err == nil {
		err = file.Sync()
	}
	if err == nil {
		err = file.Close()
	}
	if err != nil {
		return fmt.Errorf("token was issued but could not be saved; revoke it by name: %w", err)
	}
	saved = true
	_, err = fmt.Fprintln(out, "token saved")
	return err
}
