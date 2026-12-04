package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

const novaReleases = "https://api.github.com/repos/luaxlou/nova-run/releases/"
const maxNovaBinary = 64 << 20

var releaseTag = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

type upgradeRelease struct {
	Tag    string         `json:"tag_name"`
	Assets []upgradeAsset `json:"assets"`
}

type upgradeAsset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"`
	Size   int64  `json:"size"`
}

func runUpgrade(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("upgrade", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	tag := flags.String("version", "", "stable release tag")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || (*tag != "" && !releaseTag.MatchString(*tag)) {
		return fmt.Errorf("usage: nova upgrade [--version vX.Y.Z]")
	}
	path, err := os.Executable()
	if err != nil {
		return err
	}
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	osName, arch, err := detectPlatform()
	if err != nil {
		return err
	}
	assetName := "nova-" + osName + "-" + arch
	if osName == "windows" {
		assetName += ".exe"
	}
	location := novaReleases + "latest"
	if *tag != "" {
		location = novaReleases + "tags/" + *tag
	}
	transport := &http.Client{
		Timeout: 5 * time.Minute,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if request.URL.Scheme != "https" || len(via) >= 10 {
				return fmt.Errorf("unsafe release redirect")
			}
			return nil
		},
	}
	return upgradeCLI(ctx, transport, location, *tag, version, assetName, target, out)
}

func upgradeCLI(ctx context.Context, transport *http.Client, location, requested, current, assetName, target string, out io.Writer) error {
	metadata, err := releaseResponse(ctx, transport, location)
	if err != nil {
		return err
	}
	defer metadata.Close()
	var release upgradeRelease
	if err := json.NewDecoder(io.LimitReader(metadata, 1<<20)).Decode(&release); err != nil ||
		!releaseTag.MatchString(release.Tag) || (requested != "" && requested != release.Tag) {
		return fmt.Errorf("invalid stable release metadata")
	}
	if release.Tag == "v"+current {
		_, err := fmt.Fprintf(out, "Nova %s is already installed.\n", current)
		return err
	}
	currentBase := "v" + strings.SplitN(current, "-", 2)[0]
	if requested == "" && releaseTag.MatchString(currentBase) && compareStable(currentBase, release.Tag) > 0 {
		_, err := fmt.Fprintf(out, "No newer stable Nova release is available (installed %s, latest %s).\n", current, release.Tag)
		return err
	}
	for _, asset := range release.Assets {
		if asset.Name != assetName {
			continue
		}
		prefix := "https://github.com/luaxlou/nova-run/releases/download/" + release.Tag + "/"
		if asset.URL != prefix+assetName {
			return fmt.Errorf("release asset is outside the official download path")
		}
		if err := installUpgradeAsset(ctx, transport, asset, target); err != nil {
			return err
		}
		_, err := fmt.Fprintf(out, "Nova upgraded to %s.\n", strings.TrimPrefix(release.Tag, "v"))
		return err
	}
	return fmt.Errorf("no Nova release for %s", assetName)
}

func compareStable(left, right string) int {
	return slices.CompareFunc(strings.Split(left[1:], "."), strings.Split(right[1:], "."), func(a, b string) int {
		if len(a) != len(b) {
			return len(a) - len(b)
		}
		return strings.Compare(a, b)
	})
}

func releaseResponse(ctx context.Context, transport *http.Client, location string) (io.ReadCloser, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, location, nil)
	if err != nil {
		return nil, fmt.Errorf("invalid release request")
	}
	request.Header.Set("User-Agent", "nova-upgrade")
	response, err := transport.Do(request)
	if err != nil {
		return nil, fmt.Errorf("could not fetch Nova release data")
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("Nova release request returned HTTP %d", response.StatusCode)
	}
	return response.Body, nil
}

func installUpgradeAsset(ctx context.Context, transport *http.Client, asset upgradeAsset, target string) error {
	value, exists := strings.CutPrefix(asset.Digest, "sha256:")
	expected, err := hex.DecodeString(value)
	if !exists || err != nil || len(expected) != sha256.Size || asset.Size <= 0 || asset.Size > maxNovaBinary {
		return fmt.Errorf("release asset has no usable size or SHA-256 digest")
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".nova-upgrade-*")
	if err != nil {
		return fmt.Errorf("create upgrade file: %w", err)
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	body, err := releaseResponse(ctx, transport, asset.URL)
	if err != nil {
		return err
	}
	defer body.Close()
	digest := sha256.New()
	written, err := io.Copy(io.MultiWriter(tmp, digest), io.LimitReader(body, asset.Size+1))
	if err != nil || written != asset.Size || !slices.Equal(digest.Sum(nil), expected) {
		return fmt.Errorf("release asset size or SHA-256 digest does not match")
	}
	if err := tmp.Chmod(0o755); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return replaceCLI(tmp.Name(), target)
}

func replaceCLI(source, target string) error {
	if runtime.GOOS != "windows" {
		return os.Rename(source, target)
	}
	// Windows cannot replace a running executable in place. Move it aside
	// first and restore it if installing the verified replacement fails.
	backup, err := os.MkdirTemp(filepath.Dir(target), ".nova-previous-*")
	if err != nil {
		return err
	}
	previous := filepath.Join(backup, filepath.Base(target))
	if err := os.Rename(target, previous); err != nil {
		os.Remove(backup)
		return fmt.Errorf("move running Nova aside: %w", err)
	}
	if err := os.Rename(source, target); err != nil {
		if restoreErr := os.Rename(previous, target); restoreErr != nil {
			return fmt.Errorf("upgrade failed; the prior executable is at %s: %w", previous, restoreErr)
		}
		os.Remove(backup)
		return err
	}
	return nil
}
