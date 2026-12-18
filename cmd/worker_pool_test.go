package cmd

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The server decides which pools can be deleted;
// the CLI shows its refusal instead of guessing from the pool type.
func TestWorkerPoolDeleteShowsServerRefusal(t *testing.T) {
	api := newTestAPIFunc(t, func(r apiRequest) (int, string) {
		if r.Method == "DELETE" {
			return http.StatusForbidden, `{"code":"forbidden","message":"cannot modify system-managed pool"}`
		}
		return http.StatusOK, `{"id":"wp1","name":"zenfra-public","pool_type":"PUBLIC","active":true}`
	})
	testEnv(t, api.URL)
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_synthetic_key")

	_, _, err := runCLI(t, "worker-pool", "delete", "wp1", "--yes")
	if err == nil || !strings.Contains(err.Error(), "cannot modify system-managed pool") {
		t.Errorf("err = %v, want the server refusal", err)
	}
	reqs := api.Requests()
	if len(reqs) != 2 || reqs[1].Method != "DELETE" || reqs[1].Path != "/api/v1/worker-pools/wp1" {
		t.Errorf("requests = %+v, want GET then DELETE /api/v1/worker-pools/wp1", reqs)
	}
}

const poolKey = "synthetic-pool-key-0001"

func TestWorkerPoolCreateShowsKeyOnce(t *testing.T) {
	for _, mode := range []string{"table", "json", "yaml"} {
		t.Run(mode, func(t *testing.T) {
			api := writeAPI(t, fixture(t, "worker_pool_create.json"))
			stdout, stderr, err := runCLI(t, "worker-pool", "create", "--name", "private-eu", "-o", mode)
			if err != nil {
				t.Fatal(err)
			}
			oneRequest(t, api, "POST", "/api/v1/worker-pools", map[string]any{"name": "private-eu"})
			if n := strings.Count(stdout+stderr, poolKey); n != 1 {
				t.Errorf("the key shows %d times, want once:\nstdout %s\nstderr %s", n, stdout, stderr)
			}
			if strings.Contains(stderr, poolKey) {
				t.Errorf("stderr holds the key: %s", stderr)
			}
			if !strings.Contains(stderr, "not shown again") {
				t.Errorf("stderr = %q, want the store-it-now note", stderr)
			}
			if mode == "json" {
				if out := decodeOnly(t, stdout); out["api_key"] != poolKey || out["pool"] == nil {
					t.Errorf("stdout = %v, want pool and api_key", out)
				}
			}
		})
	}
}

func TestWorkerPoolCreateFlags(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--name", "p", "--type", "private"}, "unknown flag: --type"},
		{[]string{"--name", "p", "--description", "d"}, "unknown flag: --description"},
		{[]string{"--name", "  "}, "name is required"},
	} {
		api := writeAPI(t, fixture(t, "worker_pool_create.json"))
		_, _, err := runCLI(t, append([]string{"worker-pool", "create"}, c.args...)...)
		noRequest(t, api, err, c.want)
	}
}

func TestWorkerPoolUpdate(t *testing.T) {
	cases := []struct {
		name string
		args []string
		body map[string]any
	}{
		{"inactive", []string{"--active=false"}, map[string]any{"active": false}},
		{"active", []string{"--active"}, map[string]any{"active": true}},
		{"name only", []string{"--name", "eu-2"}, map[string]any{"name": "eu-2"}},
		{"both", []string{"-n", "eu-2", "--active=false"}, map[string]any{"name": "eu-2", "active": false}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			api := writeAPI(t, fixture(t, "worker_pool.json"))
			if _, _, err := runCLI(t, append([]string{"worker-pool", "update", "e1"}, c.args...)...); err != nil {
				t.Fatal(err)
			}
			oneRequest(t, api, "PATCH", "/api/v1/worker-pools/e1", c.body)
		})
	}
}

func TestWorkerPoolUpdateFlags(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, "--name or --active"},
		{[]string{"--name", "p", "--description", "d"}, "unknown flag: --description"},
	} {
		api := writeAPI(t, fixture(t, "worker_pool.json"))
		_, _, err := runCLI(t, append([]string{"worker-pool", "update", "e1"}, c.args...)...)
		noRequest(t, api, err, c.want)
	}
}

// A bad output mode is refused before the POST: after it, the one-time key
// would be lost when printing fails.
func TestWorkerPoolCreateRefusesBadOutput(t *testing.T) {
	api := writeAPI(t, fixture(t, "worker_pool_create.json"))
	_, _, err := runCLI(t, "worker-pool", "create", "--name", "p", "-o", "typo")
	noRequest(t, api, err, "unsupported output format")
}

func TestBadOutputFromConfigFileSendsNothing(t *testing.T) {
	api := writeAPI(t, fixture(t, "worker_pool_create.json"))
	dir := filepath.Join(os.Getenv("HOME"), ".zenfra")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("output: typo\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, _, err := runCLI(t, "worker-pool", "create", "--name", "p")
	noRequest(t, api, err, "unsupported output format")

	// -o on the command line overrides the config file.
	if _, _, err := runCLI(t, "worker-pool", "create", "--name", "p", "-o", "table"); err != nil {
		t.Fatalf("-o table: %v", err)
	}
	if n := len(api.Requests()); n != 1 {
		t.Errorf("sent %d requests, want 1", n)
	}
}
