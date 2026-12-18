package apiclient

import (
	"os"
	"testing"
)

// TestMain keeps the developer's real API key, endpoint and credentials file
// out of every test in this package: no test may send a real key anywhere.
func TestMain(m *testing.M) {
	_ = os.Unsetenv("ZENFRA_API_TOKEN")
	_ = os.Unsetenv("ZENFRA_API_ENDPOINT")
	home, err := os.MkdirTemp("", "zenfra-test-home-")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("HOME", home)
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}
