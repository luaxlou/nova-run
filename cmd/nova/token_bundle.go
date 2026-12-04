package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/luaxlou/glow-ops/internal/deploy"
)

// tokenBundle is a portable credential. Its Base64 representation is not encryption.
type tokenBundle struct {
	Version  int    `json:"version"`
	Endpoint string `json:"endpoint"`
	Project  string `json:"project"`
	Name     string `json:"name"`
	Token    string `json:"token"`
}

func encodeTokenBundle(bundle tokenBundle) (string, error) {
	data, err := json.Marshal(bundle)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}

func decodeTokenBundle(input string) (tokenBundle, bool, error) {
	var bundle tokenBundle
	// Our encoded JSON starts with eyJ. Paths containing delimiters are file inputs.
	if !strings.HasPrefix(input, "eyJ") || strings.ContainsAny(input, "/\\.") {
		return bundle, false, nil
	}
	if len(input) > 8192 {
		return bundle, true, fmt.Errorf("Nova token bundle is too large")
	}
	data, err := base64.RawURLEncoding.DecodeString(input)
	if err != nil {
		return bundle, true, fmt.Errorf("invalid Nova token bundle encoding")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&bundle); err != nil || decoder.Decode(new(any)) != io.EOF ||
		bundle.Version != 1 || deploy.ValidateAppName(bundle.Project) != nil ||
		deploy.ValidateAppName(bundle.Name) != nil || !fileToken.MatchString(bundle.Token) {
		return bundle, true, fmt.Errorf("invalid Nova token bundle")
	}
	return bundle, true, nil
}
