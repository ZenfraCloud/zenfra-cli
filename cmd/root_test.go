package cmd

import (
	"encoding/json"
	"fmt"
	"strings"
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

// A list as long as the API's default page can be incomplete: the note goes to
// stderr in every output mode, so -o json keeps one array on stdout.
func TestListNotesAFullPage(t *testing.T) {
	cases := []struct {
		args     []string
		key      string
		pageSize int
		note     string
	}{
		{[]string{"space", "list"}, "spaces", 100, "first page (100 spaces)"},
		{[]string{"stack", "list"}, "stacks", 100, "first page (100 stacks)"},
		{[]string{"bundle", "list"}, "bundles", 50, "first page (50 bundles)"},
		{[]string{"run", "list"}, "runs", 20, "first page (20 runs)"},
	}
	for _, c := range cases {
		for _, n := range []int{c.pageSize - 1, c.pageSize} {
			items := make([]string, n)
			for i := range items {
				items[i] = fmt.Sprintf(`{"id":"x%d"}`, i)
			}
			writeAPI(t, `{"`+c.key+`":[`+strings.Join(items, ",")+`]}`)
			stdout, stderr, err := runCLI(t, append(c.args, "-o", "json")...)
			if err != nil {
				t.Fatalf("%v with %d items: %v", c.args, n, err)
			}
			var list []any
			if err := json.Unmarshal([]byte(stdout), &list); err != nil || len(list) != n {
				t.Errorf("%v with %d items: stdout is not an array of %d: %v", c.args, n, n, err)
			}
			noted := strings.Contains(stderr, "can be incomplete") && strings.Contains(stderr, c.note)
			if noted != (n == c.pageSize) {
				t.Errorf("%v with %d items: stderr = %q", c.args, n, stderr)
			}
		}
	}
}
