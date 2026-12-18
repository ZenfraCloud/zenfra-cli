// Unit tests for authentication functionality.
// Tests token storage, retrieval, and validation logic.

package auth

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreAndLoadCredentials(t *testing.T) {
	tempDir := t.TempDir()
	originalHome := os.Getenv("HOME")
	defer func() {
		_ = os.Setenv("HOME", originalHome)
	}()
	_ = os.Setenv("HOME", tempDir)

	creds := &Credentials{
		AccessToken: "test-token",
		TokenType:   "Bearer",
		Endpoint:    "https://api.zenfra.cloud:443",
	}

	if err := StoreCredentials(creds); err != nil {
		t.Fatalf("Failed to store credentials: %v", err)
	}

	loaded, err := LoadCredentials()
	if err != nil {
		t.Fatalf("Failed to load credentials: %v", err)
	}

	if loaded.AccessToken != creds.AccessToken {
		t.Errorf("Expected access token %s, got %s", creds.AccessToken, loaded.AccessToken)
	}

	if loaded.TokenType != creds.TokenType {
		t.Errorf("Expected token type %s, got %s", creds.TokenType, loaded.TokenType)
	}

	if loaded.Endpoint != creds.Endpoint {
		t.Errorf("Expected endpoint %s, got %s", creds.Endpoint, loaded.Endpoint)
	}
}

func TestClearCredentials(t *testing.T) {
	tempDir := t.TempDir()
	originalHome := os.Getenv("HOME")
	defer func() {
		_ = os.Setenv("HOME", originalHome)
	}()
	_ = os.Setenv("HOME", tempDir)

	creds := &Credentials{
		AccessToken: "test-token",
		TokenType:   "Bearer",
	}

	if err := StoreCredentials(creds); err != nil {
		t.Fatalf("Failed to store credentials: %v", err)
	}

	if _, err := LoadCredentials(); err != nil {
		t.Fatalf("Expected stored credentials, got %v", err)
	}

	if err := ClearCredentials(); err != nil {
		t.Fatalf("Failed to clear credentials: %v", err)
	}

	if _, err := LoadCredentials(); err == nil {
		t.Fatal("Expected no credentials after clearing them")
	}
}

func TestLoadCredentialsNotFound(t *testing.T) {
	tempDir := t.TempDir()
	originalHome := os.Getenv("HOME")
	defer func() {
		_ = os.Setenv("HOME", originalHome)
	}()
	_ = os.Setenv("HOME", tempDir)

	_, err := LoadCredentials()
	if err == nil {
		t.Fatal("Expected error when loading non-existent credentials")
	}

	t.Setenv("ZENFRA_API_TOKEN", "")
	if _, err := Token("https://api.zenfra.cloud"); err == nil {
		t.Fatal("Expected Token to fail when no credentials exist")
	}
}

func TestCredentialsFilePermissions(t *testing.T) {
	tempDir := t.TempDir()
	originalHome := os.Getenv("HOME")
	defer func() {
		_ = os.Setenv("HOME", originalHome)
	}()
	_ = os.Setenv("HOME", tempDir)

	creds := &Credentials{
		AccessToken: "test-token",
		TokenType:   "Bearer",
	}

	if err := StoreCredentials(creds); err != nil {
		t.Fatalf("Failed to store credentials: %v", err)
	}

	credFile := filepath.Join(tempDir, ".zenfra", "credentials")
	info, err := os.Stat(credFile)
	if err != nil {
		t.Fatalf("Failed to stat credentials file: %v", err)
	}

	mode := info.Mode()
	if mode.Perm() != 0600 {
		t.Errorf("Expected file permissions 0600, got %o", mode.Perm())
	}
}

const apiOrigin = "https://api.zenfra.cloud:443"

func TestTokenEnvWinsOverStoredFile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := StoreCredentials(&Credentials{AccessToken: "zenfra_stored_key", TokenType: "Bearer", Endpoint: apiOrigin}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_env_key")

	got, err := Token("https://api.zenfra.cloud")
	if err != nil || got != "zenfra_env_key" {
		t.Errorf("Token() = %q, %v; want the ZENFRA_API_TOKEN key", got, err)
	}
}

// A key from ZENFRA_API_TOKEN goes to the configured endpoint, whatever the file says.
func TestTokenEnvKeyWithoutFile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_env_key")

	got, err := Token("http://127.0.0.1:8080")
	if err != nil || got != "zenfra_env_key" {
		t.Errorf("Token() = %q, %v; want the ZENFRA_API_TOKEN key", got, err)
	}
}

func TestTokenFromStoredFileSameOrigin(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ZENFRA_API_TOKEN", "")
	if err := StoreCredentials(&Credentials{AccessToken: "zenfra_stored_key", TokenType: "Bearer", Endpoint: apiOrigin}); err != nil {
		t.Fatal(err)
	}

	for _, endpoint := range []string{"https://api.zenfra.cloud", "https://API.zenfra.cloud:443/"} {
		got, err := Token(endpoint)
		if err != nil || got != "zenfra_stored_key" {
			t.Errorf("Token(%s) = %q, %v; want the stored key", endpoint, got, err)
		}
	}
}

// A stored key goes only to the origin it was checked with.
func TestTokenStoredKeyOtherOriginRefused(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ZENFRA_API_TOKEN", "")
	if err := StoreCredentials(&Credentials{AccessToken: "zenfra_stored_key", TokenType: "Bearer", Endpoint: apiOrigin}); err != nil {
		t.Fatal(err)
	}

	for _, endpoint := range []string{"https://other.example", "http://api.zenfra.cloud", "https://api.zenfra.cloud:8443"} {
		got, err := Token(endpoint)
		if err == nil || got != "" {
			t.Errorf("Token(%s) = %q, %v; want an error and no key", endpoint, got, err)
			continue
		}
		if strings.Contains(err.Error(), "zenfra_stored_key") {
			t.Errorf("error shows the key: %v", err)
		}
	}
}

// A file from an older CLI has no endpoint: the user must log in again.
func TestTokenStoredKeyWithoutEndpointRefused(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ZENFRA_API_TOKEN", "")
	dir := filepath.Join(home, ".zenfra")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := `{"access_token":"zenfra_old_key","token_type":"Bearer","expires_in":3600}`
	if err := os.WriteFile(filepath.Join(dir, "credentials"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}

	if got, err := Token("https://api.zenfra.cloud"); err == nil || got != "" {
		t.Errorf("Token() = %q, %v; want an error for a file without endpoint", got, err)
	}
}

func TestTokenNoneGivesError(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ZENFRA_API_TOKEN", "")

	if _, err := Token("https://api.zenfra.cloud"); err == nil {
		t.Error("Token() with no env key and no file: want an error")
	}
}

func TestOrigin(t *testing.T) {
	tests := map[string]string{
		"https://api.zenfra.cloud":           "https://api.zenfra.cloud:443",
		"https://API.Zenfra.cloud:443/x?y=1": "https://api.zenfra.cloud:443",
		"http://localhost:8080":              "http://localhost:8080",
		"http://[::1]/":                      "http://[::1]:80",
		"http://[fe80::1%25EN0]:9000":        "http://[fe80::1%EN0]:9000",
	}
	for raw, want := range tests {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := Origin(u); got != want {
			t.Errorf("Origin(%s) = %q, want %q", raw, got, want)
		}
	}
}

func TestStoreCredentialsTightensLooseFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".zenfra")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "credentials")
	if err := os.WriteFile(path, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := StoreCredentials(&Credentials{AccessToken: "zenfra_new_key", TokenType: "Bearer", Endpoint: apiOrigin}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %o, want 600", info.Mode().Perm())
	}
}

func TestStoreCredentialsFailedWriteKeepsOldFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := StoreCredentials(&Credentials{AccessToken: "zenfra_old_key", TokenType: "Bearer", Endpoint: apiOrigin}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, ".zenfra")
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	if err := StoreCredentials(&Credentials{AccessToken: "zenfra_new_key", TokenType: "Bearer", Endpoint: apiOrigin}); err == nil {
		t.Fatal("want an error when the directory is not writable")
	}
	_ = os.Chmod(dir, 0o700)
	creds, err := LoadCredentials()
	if err != nil || creds.AccessToken != "zenfra_old_key" {
		t.Errorf("after a failed write: %+v, %v; want the old key", creds, err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("directory has %d entries, want only the credentials file", len(entries))
	}
}

func TestValidateTokenFormat(t *testing.T) {
	for _, ok := range []string{"zenfra_abcDEF123-_x"} {
		if err := ValidateTokenFormat(ok); err != nil {
			t.Errorf("ValidateTokenFormat(%q) = %v, want nil", ok, err)
		}
	}
	// One fixed text for every bad input, so the error never shows the input.
	want := ValidateTokenFormat("").Error()
	for _, bad := range []string{"abc", "zenfra_", "Bearer zenfra_abc", "zenfra_ab c", "zenfra_ab\nc", "ZENFRA_abc"} {
		err := ValidateTokenFormat(bad)
		if err == nil {
			t.Errorf("ValidateTokenFormat(%q) = nil, want an error", bad)
			continue
		}
		if err.Error() != want {
			t.Errorf("ValidateTokenFormat(%q) = %q, want the fixed text %q", bad, err, want)
		}
	}
}
