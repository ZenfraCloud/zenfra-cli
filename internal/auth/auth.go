// Package auth manages authentication for the Zenfra CLI. It resolves the
// API key and stores it with the endpoint it was checked against.
package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/ZenfraCloud/zenfra-cli/internal/config"
)

// TokenEnv names the variable that gives the API key without a stored file.
const TokenEnv = "ZENFRA_API_TOKEN" // #nosec G101 -- the name of a variable, not a credential

// tokenPrefix starts every Zenfra API key.
const tokenPrefix = "zenfra_"

// Credentials is the ~/.zenfra/credentials file. Endpoint is the origin the
// key was checked with; the stored key goes to no other origin.
type Credentials struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	Endpoint    string `json:"endpoint,omitempty"`
}

// StoreCredentials writes a temporary file with mode 0600 in the same
// directory, then renames it over the credentials file. A failed write keeps
// the old file, and a loose mode on an old file does not carry over.
//
// The private mode and the atomic replace hold on Unix only. On Windows Go
// sets no private ACL (the file inherits the ACL of the user profile folder,
// private by default) and os.Rename is not documented as atomic; the old file
// is still kept when the write fails. Add a Windows ACL if the profile ACL is not enough.
func StoreCredentials(creds *Credentials) error {
	credentialsFile, err := config.GetCredentialsFile()
	if err != nil {
		return fmt.Errorf("failed to get credentials file path: %w", err)
	}

	data, err := json.Marshal(creds) // #nosec G117 -- this file stores the key by design, with mode 0600
	if err != nil {
		return fmt.Errorf("failed to marshal credentials: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(credentialsFile), ".credentials-*") // CreateTemp uses mode 0600
	if err != nil {
		return fmt.Errorf("failed to write credentials file: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // no effect after the rename

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to write credentials file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to write credentials file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("failed to write credentials file: %w", err)
	}
	if err := os.Rename(tmp.Name(), credentialsFile); err != nil {
		return fmt.Errorf("failed to write credentials file: %w", err)
	}

	return nil
}

func LoadCredentials() (*Credentials, error) {
	credentialsFile, err := config.GetCredentialsFile()
	if err != nil {
		return nil, fmt.Errorf("failed to get credentials file path: %w", err)
	}

	data, err := os.ReadFile(credentialsFile) // #nosec G304 -- fixed path in the user's home directory
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("not logged in: no credentials found")
		}
		return nil, fmt.Errorf("failed to read credentials file: %w", err)
	}

	var creds Credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		return nil, fmt.Errorf("failed to parse credentials: %w", err)
	}

	return &creds, nil
}

func ClearCredentials() error {
	credentialsFile, err := config.GetCredentialsFile()
	if err != nil {
		return fmt.Errorf("failed to get credentials file path: %w", err)
	}

	if err := os.Remove(credentialsFile); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove credentials file: %w", err)
	}

	return nil
}

// Token returns the API key for endpoint: ZENFRA_API_TOKEN first, else the
// stored key, but only when it was checked with the same origin.
func Token(endpoint string) (string, error) {
	if key := strings.TrimSpace(os.Getenv(TokenEnv)); key != "" {
		return key, nil
	}
	creds, err := LoadCredentials()
	if err != nil {
		return "", err
	}
	if creds.AccessToken == "" {
		return "", errors.New("not logged in: the credentials file has no API key")
	}
	if creds.Endpoint == "" {
		return "", errors.New("the stored API key has no endpoint (it is from an older zenfra version)")
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("invalid API endpoint: %w", err)
	}
	if origin := Origin(u); origin != creds.Endpoint {
		return "", fmt.Errorf("the stored API key is for %s, not for %s", creds.Endpoint, origin)
	}
	return creds.AccessToken, nil
}

// Origin is scheme://host:port with the effective port. Host names are
// lowercased; an IPv6 zone keeps its case, because Go resolves zones case-sensitively.
func Origin(u *url.URL) string {
	host, zone, hasZone := strings.Cut(u.Hostname(), "%")
	host = strings.ToLower(host)
	if hasZone {
		host += "%" + zone
	}
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	return u.Scheme + "://" + net.JoinHostPort(host, port)
}

// ValidateTokenFormat refuses a value that cannot be a Zenfra API key, before
// it is sent anywhere. The error never shows the value.
func ValidateTokenFormat(key string) error {
	rest, ok := strings.CutPrefix(key, tokenPrefix)
	if !ok || rest == "" || strings.ContainsFunc(rest, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return errors.New("this is not a Zenfra API key: a key starts with " + tokenPrefix + " and has no spaces")
	}
	return nil
}
