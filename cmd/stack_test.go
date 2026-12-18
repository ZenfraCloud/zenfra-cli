package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestStackCreate(t *testing.T) {
	api := writeAPI(t, fixture(t, "stack.json"))
	_, _, err := runCLI(t, "stack", "create", "--state-mode", "managed", "--name", "network", "--space-id", "c1",
		"--engine", "opentofu", "--engine-version", "1.8.0", "--git-repository", "https://git.example.test/infra.git",
		"--git-path", "network")
	if err != nil {
		t.Fatal(err)
	}
	oneRequest(t, api, "POST", "/api/v1/stacks", map[string]any{
		"space_id": "c1", "name": "network", "state_management": map[string]any{"mode": "managed"},
		"iac": map[string]any{"engine": "opentofu", "version": "1.8.0"},
		"source": map[string]any{"type": "raw_git", "raw_git": map[string]any{
			"url": "https://git.example.test/infra.git", "path": "network",
			"ref": map[string]any{"type": "branch", "name": "main"},
		}},
	})
}

func TestStackCreateSlugPoolBranch(t *testing.T) {
	api := writeAPI(t, fixture(t, "stack.json"))
	_, _, err := runCLI(t, "stack", "create", "--state-mode", "managed", "--name", "network", "--space-id", "c1", "--slug", "net",
		"--worker-pool-id", "e1", "--engine", "terraform", "--engine-version", "1.9.0",
		"--git-repository", "https://git.example.test/infra.git", "--git-branch", "release")
	if err != nil {
		t.Fatal(err)
	}
	oneRequest(t, api, "POST", "/api/v1/stacks", map[string]any{
		"space_id": "c1", "name": "network", "slug": "net", "worker_pool_id": "e1",
		"state_management": map[string]any{"mode": "managed"},
		"iac": map[string]any{"engine": "terraform", "version": "1.9.0"},
		"source": map[string]any{"type": "raw_git", "raw_git": map[string]any{
			"url": "https://git.example.test/infra.git", "ref": map[string]any{"type": "branch", "name": "release"},
		}},
	})
}

func TestStackCreateNeedsEngine(t *testing.T) {
	base := []string{"stack", "create", "--state-mode", "managed", "--name", "n", "--space-id", "c1", "--git-repository", "https://git.example.test/r.git"}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--engine-version", "1.8.0"}, `"engine"`},
		{[]string{"--engine", "opentofu"}, `"engine-version"`},
	} {
		api := writeAPI(t, fixture(t, "stack.json"))
		_, _, err := runCLI(t, append(append([]string{}, base...), c.args...)...)
		noRequest(t, api, err, c.want)
	}
}

func TestStackCreateRemovedDescription(t *testing.T) {
	api := writeAPI(t, fixture(t, "stack.json"))
	_, _, err := runCLI(t, "stack", "create", "--state-mode", "managed", "--name", "n", "--space-id", "c1", "--engine", "opentofu",
		"--engine-version", "1.8.0", "--git-repository", "https://git.example.test/r.git", "--description", "x")
	noRequest(t, api, err, "unknown flag: --description")
}

// The server validates the repository URL; the CLI sends it and shows the API error.
func TestStackCreateSendsURLUnchecked(t *testing.T) {
	api := writeAPI(t, fixture(t, "stack.json"))
	if _, _, err := runCLI(t, "stack", "create", "--state-mode", "managed", "--name", "n", "--space-id", "c1", "--engine", "opentofu",
		"--engine-version", "1.8.0", "--git-repository", "git@git.example.test:org/r.git"); err != nil {
		t.Fatal(err)
	}
	if n := len(api.Requests()); n != 1 {
		t.Errorf("sent %d requests, want 1", n)
	}
}

// Each mode is sent as given, in a state_management block, in one POST.
func TestStackCreateStateMode(t *testing.T) {
	for mode, answer := range map[string]string{"managed": "stack.json", "external": "stack_external.json"} {
		api := writeAPI(t, fixture(t, answer))
		if _, _, err := runCLI(t, "stack", "create", "--state-mode", mode, "--name", "network", "--space-id", "c1",
			"--engine", "opentofu", "--engine-version", "1.8.0", "--git-repository", "https://git.example.test/infra.git"); err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		oneRequest(t, api, "POST", "/api/v1/stacks", map[string]any{
			"space_id": "c1", "name": "network", "state_management": map[string]any{"mode": mode},
			"iac": map[string]any{"engine": "opentofu", "version": "1.8.0"},
			"source": map[string]any{"type": "raw_git", "raw_git": map[string]any{
				"url": "https://git.example.test/infra.git", "ref": map[string]any{"type": "branch", "name": "main"},
			}},
		})
	}
}

// --state-mode has no default and takes exactly managed or external: a
// missing flag and any other value get the same message, before any request.
func TestStackCreateRefusesStateMode(t *testing.T) {
	base := []string{"stack", "create", "--name", "n", "--space-id", "c1", "--engine", "opentofu",
		"--engine-version", "1.8.0", "--git-repository", "https://git.example.test/r.git"}
	for _, extra := range [][]string{nil, {"--state-mode", ""}, {"--state-mode", "  "}, {"--state-mode", " external"},
		{"--state-mode", "External"}, {"--state-mode", "hybrid"}} {
		api := writeAPI(t, fixture(t, "stack.json"))
		_, _, err := runCLI(t, append(append([]string{}, base...), extra...)...)
		noRequest(t, api, err, "--state-mode must be managed or external")
		for _, want := range []string{"Zenfra stores and locks the Terraform state", `own backend "s3" block`} {
			if err != nil && !strings.Contains(err.Error(), want) {
				t.Errorf("%q: err = %v, want %q", extra, err, want)
			}
		}
	}
}

// stackAnswer is the stack.json answer with a state_management block, or
// without one (the legacy answer) when block is "".
func stackAnswer(t *testing.T, block string) string {
	t.Helper()
	answer := fixture(t, "stack.json")
	if block == "" {
		return answer
	}
	return `{"state_management": ` + block + `,` + strings.TrimPrefix(strings.TrimSpace(answer), "{")
}

// createWithMode runs stack create with --state-mode mode and the output format.
func createWithMode(t *testing.T, mode, format string) (stdout, stderr string, err error) {
	t.Helper()
	return runCLI(t, "stack", "create", "--state-mode", mode, "--name", "network", "--space-id", "c1",
		"--engine", "opentofu", "--engine-version", "1.8.0", "--git-repository", "https://git.example.test/infra.git",
		"-o", format)
}

// The mode in the answer matches the requested one; no block is managed.
func TestStackCreateChecksStateModeMatch(t *testing.T) {
	for _, c := range []struct{ mode, block string }{
		{"managed", `{"mode": "managed"}`}, {"external", `{"mode": "external"}`}, {"managed", ""},
	} {
		api := writeAPI(t, stackAnswer(t, c.block))
		stdout, stderr, err := createWithMode(t, c.mode, "table")
		if err != nil || !strings.Contains(stdout, "65f0c0ffee0000000000d001") || !strings.Contains(stderr, "created successfully") {
			t.Errorf("%s with block %s: err = %v, stdout %q, stderr %q", c.mode, c.block, err, stdout, stderr)
		}
		if n := len(api.Requests()); n != 1 {
			t.Errorf("%s with block %s: sent %d requests, want 1", c.mode, c.block, n)
		}
	}
}

// Another mode in the answer fails the command: nothing on stdout in any
// format, the stack ID, both modes and "do not run it" on stderr, no usage,
// and no request after the POST (no delete, no retry).
func TestStackCreateChecksStateModeMismatch(t *testing.T) {
	for _, c := range []struct{ mode, block, got string }{
		{"external", "", "managed"},
		{"external", `{"mode": "managed"}`, "managed"},
		{"managed", `{"mode": "external"}`, "external"},
		{"managed", `{}`, ""},
		{"managed", `{"mode": ""}`, ""},
		{"external", `{"mode": "hybrid"}`, "hybrid"},
	} {
		for _, format := range []string{"table", "json", "yaml"} {
			name := c.mode + " with block " + c.block + " -o " + format
			api := writeAPI(t, stackAnswer(t, c.block))
			stdout, stderr, err := createWithMode(t, c.mode, format)
			if err == nil {
				t.Errorf("%s: no error", name)
			}
			if reqs := api.Requests(); len(reqs) != 1 || reqs[0].Method != "POST" || reqs[0].Path != "/api/v1/stacks" {
				t.Errorf("%s: requests = %+v, want one POST /api/v1/stacks", name, reqs)
			}
			if stdout != "" {
				t.Errorf("%s: stdout = %q, want nothing", name, stdout)
			}
			for _, want := range []string{"65f0c0ffee0000000000d001", fmt.Sprintf("%q", c.mode), fmt.Sprintf("%q", c.got),
				"Do not run it", "zenfra stack delete 65f0c0ffee0000000000d001"} {
				if !strings.Contains(stderr, want) {
					t.Errorf("%s: stderr = %q, want %q", name, stderr, want)
				}
			}
			for _, unwanted := range []string{"created successfully", "Usage:"} {
				if strings.Contains(stderr, unwanted) {
					t.Errorf("%s: stderr = %q, has %q", name, stderr, unwanted)
				}
			}
		}
	}
}

func TestStackGetStateMode(t *testing.T) {
	api := writeAPI(t, fixture(t, "stack_external.json"))
	stdout, _, err := runCLI(t, "stack", "get", "65f0c0ffee0000000000d001")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout, "\nState Mode: external\n") {
		t.Errorf("stdout = %q, want State Mode: external", stdout)
	}
	if reqs := api.Requests(); len(reqs) != 1 || reqs[0].Method != "GET" {
		t.Errorf("requests = %+v, want one GET", reqs)
	}
}

// The state mode is fixed at creation: stack update has no flag for it.
func TestStackUpdateHasNoStateMode(t *testing.T) {
	api := writeAPI(t, fixture(t, "stack.json"))
	_, _, err := runCLI(t, "stack", "update", "65f0c0ffee0000000000d001", "--state-mode", "external")
	noRequest(t, api, err, "unknown flag: --state-mode")
}

func TestStackUpdate(t *testing.T) {
	cases := []struct {
		name string
		args []string
		body map[string]any
	}{
		{"name only", []string{"--name", "net2"}, map[string]any{"name": "net2"}},
		{"worker pool", []string{"--worker-pool-id", "e2"}, map[string]any{"worker_pool_id": "e2", "allow_public_pool": false}},
		{"both", []string{"-n", "net2", "--worker-pool-id", "e2"}, map[string]any{"name": "net2", "worker_pool_id": "e2", "allow_public_pool": false}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			api := writeAPI(t, fixture(t, "stack.json"))
			if _, _, err := runCLI(t, append([]string{"stack", "update", "d1"}, c.args...)...); err != nil {
				t.Fatal(err)
			}
			oneRequest(t, api, "PUT", "/api/v1/stacks/d1", c.body)
		})
	}
}

func TestStackUpdateNeedsAField(t *testing.T) {
	api := writeAPI(t, fixture(t, "stack.json"))
	_, _, err := runCLI(t, "stack", "update", "d1")
	noRequest(t, api, err, "give --name, --worker-pool-id or a source flag")
}

func TestStackUpdateRemovedFlags(t *testing.T) {
	api := writeAPI(t, fixture(t, "stack.json"))
	_, _, err := runCLI(t, "stack", "update", "d1", "--name", "n", "--description", "x")
	noRequest(t, api, err, "unknown flag: --description")
}

func TestStackAttachBundle(t *testing.T) {
	api := writeAPI(t, `{"message":"bundle attached successfully"}`)
	if _, _, err := runCLI(t, "stack", "attach-bundle", "d1", "--bundle-id", "aa01"); err != nil {
		t.Fatal(err)
	}
	oneRequest(t, api, "POST", "/api/v1/stacks/d1/bundles", map[string]any{"bundle_id": "aa01"})
}

func TestStackAttachBundleHasNoPriority(t *testing.T) {
	api := writeAPI(t, `{"message":"bundle attached successfully"}`)
	_, _, err := runCLI(t, "stack", "attach-bundle", "d1", "--bundle-id", "aa01", "--priority", "5")
	noRequest(t, api, err, "unknown flag: --priority")
}

// A required flag given as "" or spaces is a usage error, not a request.
func TestStackCreateRefusesBlankRequired(t *testing.T) {
	valid := map[string]string{"--name": "n", "--space-id": "c1", "--engine": "opentofu",
		"--engine-version": "1.8.0", "--git-repository": "https://git.example.test/r.git"}
	for blank := range valid {
		for _, value := range []string{"", "  "} {
			args := []string{"stack", "create", "--state-mode", "managed"}
			for flag, v := range valid {
				if flag == blank {
					v = value
				}
				args = append(args, flag, v)
			}
			api := writeAPI(t, fixture(t, "stack.json"))
			_, _, err := runCLI(t, args...)
			noRequest(t, api, err, strings.TrimPrefix(blank, "--")+" is required")
		}
	}
}

// vcsFlags are the three flags of a vcs source, with synthetic IDs.
var vcsFlags = []string{"--vcs-provider", "gitlab",
	"--vcs-integration-id", "65f0c0ffee0000000000a101", "--vcs-repository-id", "65f0c0ffee0000000000a201"}

func TestStackCreateVCS(t *testing.T) {
	api := writeAPI(t, fixture(t, "stack_vcs.json"))
	args := append([]string{"stack", "create", "--state-mode", "managed", "--name", "network-vcs", "--space-id", "c1",
		"--engine", "terraform", "--engine-version", "1.9.0", "--git-path", "infra"}, vcsFlags...)
	if _, _, err := runCLI(t, args...); err != nil {
		t.Fatal(err)
	}
	oneRequest(t, api, "POST", "/api/v1/stacks", map[string]any{
		"space_id": "c1", "name": "network-vcs", "state_management": map[string]any{"mode": "managed"},
		"iac": map[string]any{"engine": "terraform", "version": "1.9.0"},
		"source": map[string]any{"type": "vcs", "vcs": map[string]any{
			"provider": "gitlab", "integration_id": "65f0c0ffee0000000000a101",
			"repository_id": "65f0c0ffee0000000000a201", "path": "infra",
			"ref": map[string]any{"type": "branch", "name": "main"},
		}},
	})
}

// The source flags are checked before any request: one source, and the
// three vcs flags together.
func TestStackCreateSourceFlagRules(t *testing.T) {
	base := []string{"stack", "create", "--state-mode", "managed", "--name", "n", "--space-id", "c1", "--engine", "terraform", "--engine-version", "1.9.0"}
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"no source", nil, "[git-repository vcs-repository-id]"},
		{"both sources", append([]string{"--git-repository", "https://git.example.test/r.git"}, vcsFlags...), "none of the others can be"},
		{"vcs flags incomplete", vcsFlags[:4], "missing [vcs-repository-id]"},
		{"git and one vcs flag", []string{"--git-repository", "https://git.example.test/r.git", "--vcs-provider", "gitlab"}, "must all be set"},
	} {
		t.Run(c.name, func(t *testing.T) {
			api := writeAPI(t, fixture(t, "stack_vcs.json"))
			_, _, err := runCLI(t, append(append([]string{}, base...), c.args...)...)
			noRequest(t, api, err, c.want)
		})
	}
}

// A vcs flag given as "" or spaces is a usage error, not a request.
func TestStackCreateRefusesBlankVCS(t *testing.T) {
	for i := 0; i < len(vcsFlags); i += 2 {
		for _, value := range []string{"", "  "} {
			flags := append([]string{}, vcsFlags...)
			flags[i+1] = value
			api := writeAPI(t, fixture(t, "stack_vcs.json"))
			_, _, err := runCLI(t, append([]string{"stack", "create", "--state-mode", "managed", "--name", "n", "--space-id", "c1",
				"--engine", "terraform", "--engine-version", "1.9.0"}, flags...)...)
			noRequest(t, api, err, strings.TrimPrefix(vcsFlags[i], "--")+" is required")
		}
	}
}

// rawGitRelease is a raw_git stack on a branch other than main.
const rawGitRelease = `{"id":"d1","name":"network","source":{"type":"raw_git","raw_git":` +
	`{"url":"https://git.example.test/infra.git","ref":{"type":"branch","name":"release"},"path":"network"}}}`

// stackAPI answers GET /stacks/d1 with status and current, and a PUT with the stack.
func stackAPI(t *testing.T, status int, current string) *testAPI {
	t.Helper()
	api := newTestAPIFunc(t, func(r apiRequest) (int, string) {
		if r.Method == "GET" {
			return status, current
		}
		if strings.HasSuffix(r.Path, "/source") {
			return http.StatusOK, fixture(t, "stack_source_update.json")
		}
		return http.StatusOK, fixture(t, "stack_vcs.json")
	})
	testEnv(t, api.URL)
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_synthetic_key")
	return api
}

func vcsBody(branch string, path any) map[string]any {
	vcs := map[string]any{"provider": "gitlab", "integration_id": "65f0c0ffee0000000000a101",
		"repository_id": "65f0c0ffee0000000000a201", "ref": map[string]any{"type": "branch", "name": branch}}
	if path != nil {
		vcs["path"] = path
	}
	return map[string]any{"type": "vcs", "vcs": vcs}
}

func rawBody(branch string, path any) map[string]any {
	raw := map[string]any{"url": "https://git.example.test/next.git", "ref": map[string]any{"type": "branch", "name": branch}}
	if path != nil {
		raw["path"] = path
	}
	return map[string]any{"type": "raw_git", "raw_git": raw}
}

// The source route (PUT /stacks/{id}/source, Write) and the general update
// (PUT /stacks/{id}, Admin).
const sourcePath, stackPath = "/api/v1/stacks/d1/source", "/api/v1/stacks/d1"

// A partial source reads the stack first and keeps the branch and path the
// flags do not give; one PUT carries exactly one source arm. A source-only
// change goes to the source route; with --name or --worker-pool-id the
// general update carries every field.
func TestStackUpdateSource(t *testing.T) {
	newURL := []string{"--git-repository", "https://git.example.test/next.git"}
	rawDev := map[string]any{"type": "raw_git", "raw_git": map[string]any{
		"url": "https://git.example.test/infra.git", "ref": map[string]any{"type": "branch", "name": "dev"}, "path": "network"}}
	cases := []struct {
		name    string
		current string
		args    []string
		path    string
		body    map[string]any
	}{
		{"raw_git to vcs keeps branch and path", rawGitRelease, vcsFlags, sourcePath, map[string]any{"source": vcsBody("release", "network")}},
		{"vcs to raw_git keeps branch and path", fixture(t, "stack_vcs.json"), newURL, sourcePath, map[string]any{"source": rawBody("release", "infra")}},
		{"branch only keeps the vcs repository", fixture(t, "stack_vcs.json"), []string{"--git-branch", "dev"},
			sourcePath, map[string]any{"source": vcsBody("dev", "infra")}},
		{"empty path is the repository root", fixture(t, "stack_vcs.json"), []string{"--git-path", ""},
			sourcePath, map[string]any{"source": vcsBody("release", nil)}},
		{"name and branch", rawGitRelease, []string{"--name", "n2", "--git-branch", "dev"},
			stackPath, map[string]any{"name": "n2", "source": rawDev}},
		{"unassigned pool and branch", rawGitRelease, []string{"--worker-pool-id", "", "--git-branch", "dev"},
			stackPath, map[string]any{"worker_pool_id": "", "allow_public_pool": false, "source": rawDev}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			api := stackAPI(t, http.StatusOK, c.current)
			if _, _, err := runCLI(t, append([]string{"stack", "update", "d1"}, c.args...)...); err != nil {
				t.Fatal(err)
			}
			want := []apiRequest{{Method: "GET", Path: "/api/v1/stacks/d1"}, {Method: "PUT", Path: c.path, Body: c.body}}
			got := api.Requests()
			for i := range got {
				got[i].Auth, got[i].Query = "", ""
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("requests = %+v\nwant %+v", got, want)
			}
		})
	}
}

// A complete source (repository, branch and path) needs no read of the stack.
func TestStackUpdateCompleteSource(t *testing.T) {
	completeVCS := append(append([]string{}, vcsFlags...), "--git-branch", "main", "--git-path", "infra")
	for _, c := range []struct {
		name string
		args []string
		path string
		body map[string]any
	}{
		{"raw_git", []string{"--git-repository", "https://git.example.test/next.git", "--git-branch", "main", "--git-path", ""},
			sourcePath, map[string]any{"source": rawBody("main", nil)}},
		{"vcs", completeVCS, sourcePath, map[string]any{"source": vcsBody("main", "infra")}},
		{"name and vcs", append([]string{"--name", "n2"}, completeVCS...),
			stackPath, map[string]any{"name": "n2", "source": vcsBody("main", "infra")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			api := stackAPI(t, http.StatusOK, "")
			if _, _, err := runCLI(t, append([]string{"stack", "update", "d1"}, c.args...)...); err != nil {
				t.Fatal(err)
			}
			oneRequest(t, api, "PUT", c.path, c.body)
		})
	}
}

// The source route answers the source and the triggers, without the stack's
// ID or name: the message names the stack by the ID given.
func TestStackUpdateSourceOutput(t *testing.T) {
	stackAPI(t, http.StatusOK, fixture(t, "stack_vcs.json"))
	stdout, stderr, err := runCLI(t, "stack", "update", "d1", "--git-branch", "dev")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr, "Source of stack 'd1' updated successfully!") {
		t.Errorf("stderr = %q", stderr)
	}
	for _, want := range []string{"Source: gitlab 65f0c0ffee0000000000a201\n", "Runs on Push: true\n", "Pull Request Plans: false\n"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout does not contain %q:\n%s", want, stdout)
		}
	}

	stackAPI(t, http.StatusOK, fixture(t, "stack_vcs.json"))
	stdout, _, err = runCLI(t, "stack", "update", "d1", "--git-branch", "dev", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	var want, got any
	_ = json.Unmarshal([]byte(fixture(t, "stack_source_update.json")), &want)
	if err := json.Unmarshal([]byte(stdout), &got); err != nil || !reflect.DeepEqual(want, got) {
		t.Errorf("-o json = %s, want the API answer", stdout)
	}
}

// A 403 is not tried again through the other route; the message names the
// role that the route asked for: Write for a source-only change, Admin for
// the general update.
func TestStackUpdateForbiddenSendsOneRequest(t *testing.T) {
	completeVCS := append(append([]string{}, vcsFlags...), "--git-branch", "main", "--git-path", "infra")
	for _, c := range []struct {
		name, path, role string
		args             []string
	}{
		{"source only", sourcePath, "Write", completeVCS},
		{"name only", stackPath, "Admin", []string{"--name", "n2"}},
		{"name and source", stackPath, "Admin", append([]string{"--name", "n2"}, completeVCS...)},
	} {
		t.Run(c.name, func(t *testing.T) {
			var mu sync.Mutex
			var paths []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				paths = append(paths, r.Method+" "+r.URL.Path)
				mu.Unlock()
				scope := "role:admin"
				if strings.HasSuffix(r.URL.Path, "/source") {
					scope = "role:write"
				}
				w.Header().Set("WWW-Authenticate", `Bearer error="insufficient_scope", scope="`+scope+`"`)
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"error":"insufficient_role","message":"insufficient permissions"}`))
			}))
			defer server.Close()
			testEnv(t, server.URL)
			t.Setenv("ZENFRA_API_TOKEN", "zenfra_synthetic_key")

			_, _, err := runCLI(t, append([]string{"stack", "update", "d1"}, c.args...)...)
			if err == nil || !strings.Contains(err.Error(), "at least the "+c.role+" role") {
				t.Errorf("err = %v, want the %s role", err, c.role)
			}
			mu.Lock()
			defer mu.Unlock()
			if want := []string{"PUT " + c.path}; !reflect.DeepEqual(paths, want) {
				t.Errorf("requests = %v, want %v", paths, want)
			}
		})
	}
}

// A failed read sends no write; so does a source type the CLI cannot keep.
func TestStackUpdateSourceReadRefusals(t *testing.T) {
	for _, c := range []struct {
		name    string
		status  int
		current string
		want    string
	}{
		{"failed GET", http.StatusNotFound, `{"error":"not_found","message":"stack not found"}`, "stack not found"},
		{"unknown source type", http.StatusOK, `{"id":"d1","source":{"type":"s3_bucket"}}`, "give --git-repository or the --vcs-* flags"},
		{"type and arm differ", http.StatusOK, `{"id":"d1","source":{"type":"s3_bucket","raw_git":` +
			`{"url":"https://git.example.test/infra.git","ref":{"type":"branch","name":"main"}}}}`, "give --git-repository or the --vcs-* flags"},
		{"two arms", http.StatusOK, `{"id":"d1","source":{"type":"vcs","raw_git":{"url":"https://git.example.test/infra.git"},` +
			`"vcs":{"provider":"gitlab","integration_id":"a1","repository_id":"a2","ref":{"type":"branch","name":"main"}}}}`,
			"give --git-repository or the --vcs-* flags"},
	} {
		t.Run(c.name, func(t *testing.T) {
			api := stackAPI(t, c.status, c.current)
			_, _, err := runCLI(t, "stack", "update", "d1", "--git-branch", "dev")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want %q", err, c.want)
			}
			if reqs := api.Requests(); len(reqs) != 1 || reqs[0].Method != "GET" {
				t.Errorf("requests = %+v, want only the GET", reqs)
			}
		})
	}
}

// Flag rules and blank values are refused before any request.
func TestStackUpdateSourceFlagRules(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"both sources", append([]string{"--git-repository", "https://git.example.test/r.git"}, vcsFlags...), "none of the others can be"},
		{"vcs flags incomplete", vcsFlags[:4], "missing [vcs-repository-id]"},
		{"blank repository", []string{"--git-repository", " "}, "git-repository is required"},
		{"blank vcs provider", append([]string{"--vcs-provider", ""}, vcsFlags[2:]...), "vcs-provider is required"},
		{"blank branch", []string{"--git-branch", ""}, "git-branch is required"},
	} {
		t.Run(c.name, func(t *testing.T) {
			api := stackAPI(t, http.StatusOK, fixture(t, "stack_vcs.json"))
			_, _, err := runCLI(t, append([]string{"stack", "update", "d1"}, c.args...)...)
			noRequest(t, api, err, c.want)
		})
	}
}
