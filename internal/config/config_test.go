// Unit tests for configuration management.
// Tests config file operations and default values.

package config

import (
	"os"
	"testing"

	"github.com/spf13/viper"
)

func TestInitDefaults(t *testing.T) {
	t.Setenv("ZENFRA_API_ENDPOINT", "")
	viper.Reset()
	InitDefaults()

	apiURL := viper.GetString("api_url")
	if apiURL != DefaultAPIURL {
		t.Errorf("Expected default API URL %s, got %s", DefaultAPIURL, apiURL)
	}

	output := viper.GetString("output")
	if output != "table" {
		t.Errorf("Expected default output format 'table', got %s", output)
	}
}

func TestDefaultAPIURLIsRealHost(t *testing.T) {
	t.Setenv("ZENFRA_API_ENDPOINT", "")
	viper.Reset()
	InitDefaults()

	if got := GetAPIURL(); got != "https://api.zenfra.cloud" {
		t.Errorf("default api_url = %q, want https://api.zenfra.cloud", got)
	}
}

func TestEndpointEnvChangesAPIURL(t *testing.T) {
	t.Setenv("ZENFRA_API_ENDPOINT", "https://api.example.test")
	viper.Reset()
	InitDefaults()

	if got := GetAPIURL(); got != "https://api.example.test" {
		t.Errorf("api_url = %q, want the ZENFRA_API_ENDPOINT value", got)
	}
}

func TestGetAPIURL(t *testing.T) {
	t.Setenv("ZENFRA_API_ENDPOINT", "")
	viper.Reset()
	InitDefaults()

	apiURL := GetAPIURL()
	if apiURL != DefaultAPIURL {
		t.Errorf("Expected API URL %s, got %s", DefaultAPIURL, apiURL)
	}
}

func TestSetAPIURL(t *testing.T) {
	t.Setenv("ZENFRA_API_ENDPOINT", "")
	tempDir := t.TempDir()
	originalHome := os.Getenv("HOME")
	defer func() {
		_ = os.Setenv("HOME", originalHome)
	}()
	_ = os.Setenv("HOME", tempDir)

	viper.Reset()
	InitDefaults()

	testURL := "https://api.test.com"
	err := SetAPIURL(testURL)
	if err != nil {
		t.Fatalf("Failed to set API URL: %v", err)
	}

	apiURL := GetAPIURL()
	if apiURL != testURL {
		t.Errorf("Expected API URL %s, got %s", testURL, apiURL)
	}
}

func TestGetConfigDir(t *testing.T) {
	tempDir := t.TempDir()
	originalHome := os.Getenv("HOME")
	defer func() {
		_ = os.Setenv("HOME", originalHome)
	}()
	_ = os.Setenv("HOME", tempDir)

	configDir, err := GetConfigDir()
	if err != nil {
		t.Fatalf("Failed to get config dir: %v", err)
	}

	expectedDir := tempDir + "/.zenfra"
	if configDir != expectedDir {
		t.Errorf("Expected config dir %s, got %s", expectedDir, configDir)
	}

	info, err := os.Stat(configDir)
	if err != nil {
		t.Fatalf("Config directory was not created: %v", err)
	}

	if !info.IsDir() {
		t.Fatal("Config path is not a directory")
	}
}

func TestGetCredentialsFile(t *testing.T) {
	tempDir := t.TempDir()
	originalHome := os.Getenv("HOME")
	defer func() {
		_ = os.Setenv("HOME", originalHome)
	}()
	_ = os.Setenv("HOME", tempDir)

	credFile, err := GetCredentialsFile()
	if err != nil {
		t.Fatalf("Failed to get credentials file: %v", err)
	}

	expectedFile := tempDir + "/.zenfra/credentials"
	if credFile != expectedFile {
		t.Errorf("Expected credentials file %s, got %s", expectedFile, credFile)
	}
}

func TestGetOutputFormat(t *testing.T) {
	viper.Reset()
	InitDefaults()

	format := GetOutputFormat()
	if format != "table" {
		t.Errorf("Expected default output format 'table', got %s", format)
	}

	viper.Set("output", "json")
	format = GetOutputFormat()
	if format != "json" {
		t.Errorf("Expected output format 'json', got %s", format)
	}
}
