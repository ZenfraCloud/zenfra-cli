package cmd

import (
	"testing"

	"github.com/ZenfraCloud/zenfra-cli/internal/config"
)

// initConfig must read only ZENFRA_API_ENDPOINT from the environment. A general
// variable such as API_URL must not change the host that gets the API key.
func TestInitConfigIgnoresGeneralEnv(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ZENFRA_API_ENDPOINT", "")
	t.Setenv("API_URL", "https://other.example.test")
	t.Setenv("OUTPUT", "json")

	initConfig()

	if got := config.GetAPIURL(); got != config.DefaultAPIURL {
		t.Errorf("API_URL changed api_url to %q", got)
	}
	if got := config.GetOutputFormat(); got != "table" {
		t.Errorf("OUTPUT changed output to %q", got)
	}
}

func TestInitConfigReadsEndpointEnv(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ZENFRA_API_ENDPOINT", "https://api.example.test")

	initConfig()

	if got := config.GetAPIURL(); got != "https://api.example.test" {
		t.Errorf("api_url = %q, want the ZENFRA_API_ENDPOINT value", got)
	}
}
