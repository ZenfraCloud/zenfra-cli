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

// createAttachArgs are the stack create arguments with the two cloud
// integration flags; the stack goes into space c001, where ca01 is in scope.
func createAttachArgs(integration, permission string, extra ...string) []string {
	return append([]string{"stack", "create", "--state-mode", "managed", "--name", "network",
		"--space-id", "65f0c0ffee0000000000c001", "--engine", "opentofu", "--engine-version", "1.8.0",
		"--git-repository", "https://git.example.test/infra.git",
		"--cloud-integration-id", integration, "--cloud-integration-permission", permission}, extra...)
}

// createAttachAPI answers the integration list with list, POST /stacks with
// stack, and the attach with attachStatus and attachBody.
func createAttachAPI(t *testing.T, list, stack string, attachStatus int, attachBody string) *testAPI {
	t.Helper()
	api := newTestAPIFunc(t, func(r apiRequest) (int, string) {
		switch {
		case r.Method == "GET" && r.Path == "/api/v1/cloud/integrations":
			return http.StatusOK, list
		case r.Method == "POST" && r.Path == "/api/v1/stacks":
			return http.StatusCreated, stack
		}
		return attachStatus, attachBody
	})
	testEnv(t, api.URL)
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_synthetic_key")
	return api
}

// requestLine is "METHOD path[?query]" of each request.
func requestLines(api *testAPI) []string {
	var lines []string
	for _, r := range api.Requests() {
		line := r.Method + " " + r.Path
		if r.Query != "" {
			line += "?" + r.Query
		}
		lines = append(lines, line)
	}
	return lines
}

const (
	preflightLine = "GET /api/v1/cloud/integrations?space_id=65f0c0ffee0000000000c001"
	attachLine    = "POST " + ciPath
)

// The flags go together, the ID is not blank, and the permission is exact,
// before any request.
func TestStackCreateCloudIntegrationRefused(t *testing.T) {
	base := []string{"stack", "create", "--state-mode", "managed", "--name", "n", "--space-id", "c1",
		"--engine", "opentofu", "--engine-version", "1.8.0", "--git-repository", "https://git.example.test/r.git"}
	for _, tt := range []struct {
		name  string
		extra []string
		want  string
	}{
		{"id only", []string{"--cloud-integration-id", ciID}, "--cloud-integration-id and --cloud-integration-permission go together"},
		{"permission only", []string{"--cloud-integration-permission", "read"}, "--cloud-integration-id and --cloud-integration-permission go together"},
		{"blank id", []string{"--cloud-integration-id", " ", "--cloud-integration-permission", "read"}, "--cloud-integration-id must not be blank"},
		{"empty permission", []string{"--cloud-integration-id", ciID, "--cloud-integration-permission", ""}, "--cloud-integration-permission must be read or write"},
		{"spaces", []string{"--cloud-integration-id", ciID, "--cloud-integration-permission", "  "}, "--cloud-integration-permission must be read or write"},
		{"leading space", []string{"--cloud-integration-id", ciID, "--cloud-integration-permission", " write"}, "--cloud-integration-permission must be read or write"},
		{"capital", []string{"--cloud-integration-id", ciID, "--cloud-integration-permission", "Write"}, "--cloud-integration-permission must be read or write"},
		{"admin", []string{"--cloud-integration-id", ciID, "--cloud-integration-permission", "admin"}, "--cloud-integration-permission must be read or write"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api := writeAPI(t, fixture(t, "stack.json"))
			_, _, err := runCLI(t, append(append([]string{}, base...), tt.extra...)...)
			noRequest(t, api, err, tt.want)
		})
	}
}

// The integration is checked first, the stack is created, then attached; the
// stack stays the only object on stdout.
func TestStackCreateCloudIntegration(t *testing.T) {
	for _, permission := range []string{"read", "write"} {
		for _, format := range []string{"table", "json", "yaml"} {
			t.Run(permission+" -o "+format, func(t *testing.T) {
				write := permission == "write"
				api := createAttachAPI(t, fixture(t, "cloud_integrations_list.json"), fixture(t, "stack.json"),
					http.StatusCreated, attachAnswer(t, map[string]any{"write": write}))
				stdout, stderr, err := runCLI(t, createAttachArgs(ciID, permission, "-o", format)...)
				if err != nil {
					t.Fatal(err)
				}
				if got := requestLines(api); !reflect.DeepEqual(got, []string{preflightLine, "POST /api/v1/stacks", attachLine}) {
					t.Errorf("requests = %q", got)
				}
				if body := api.Requests()[2].Body; !reflect.DeepEqual(body, map[string]any{"stack_id": ciStack, "read": true, "write": write}) {
					t.Errorf("attach body = %v", body)
				}
				switch format {
				case "json":
					if obj := decodeOnly(t, stdout); obj["id"] != ciStack || obj["integration_id"] != nil {
						t.Errorf("stdout is not the stack: %v", obj)
					}
				case "yaml":
					if !strings.HasPrefix(stdout, "id: "+ciStack+"\n") || strings.Contains(stdout, "integration_id") {
						t.Errorf("stdout is not the stack:\n%s", stdout)
					}
				default:
					if !strings.Contains(stdout, "ID: "+ciStack+"\n") || strings.Contains(stdout, "Attachment ID") {
						t.Errorf("stdout is not the stack:\n%s", stdout)
					}
				}
				line := "Cloud integration " + ciID + " attached to stack " + ciStack + " (attachment 65f0c0ffee0000000000cb01, permission " +
					permission + "). For its external IDs: zenfra cloud-integration list-attachments " + ciID
				if !strings.Contains(stderr, "created successfully") || !strings.Contains(stderr, line) {
					t.Errorf("stderr = %q, want the success line and %q", stderr, line)
				}
				if strings.Contains(stderr, "zenfra@") {
					t.Errorf("stderr has an external ID: %q", stderr)
				}
			})
		}
	}
}

// IDs are compared by value: the list and the attach answer are lower case.
func TestStackCreateCloudIntegrationUpperCaseID(t *testing.T) {
	api := createAttachAPI(t, fixture(t, "cloud_integrations_list.json"), fixture(t, "stack.json"),
		http.StatusCreated, fixture(t, "cloud_attachment.json"))
	if _, _, err := runCLI(t, createAttachArgs(strings.ToUpper(ciID), "write")...); err != nil {
		t.Fatal(err)
	}
	if n := len(api.Requests()); n != 3 {
		t.Errorf("sent %d requests, want 3", n)
	}
}

// A refused preflight sends only the GET: the stack is not created.
func TestStackCreateCloudIntegrationPreflight(t *testing.T) {
	var list map[string]any
	_ = json.Unmarshal([]byte(fixture(t, "cloud_integrations_list.json")), &list)
	list["integrations"].([]any)[0].(map[string]any)["status"] = "disabled"
	disabled, _ := json.Marshal(list)
	for _, tt := range []struct {
		name, list, want string
		status           int
	}{
		{"not listed", `{"integrations":[],"total":0}`, "not found, or not in space 65f0c0ffee0000000000c001 or a parent space of it", 200},
		{"disabled", string(disabled), "is disabled, not active", 200},
		{"list error", `{"error":"internal","message":"boom"}`, "API error (500): boom", 500},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api := newTestAPI(t, tt.status, tt.list)
			testEnv(t, api.URL)
			t.Setenv("ZENFRA_API_TOKEN", "zenfra_synthetic_key")
			_, _, err := runCLI(t, createAttachArgs(ciID, "read")...)
			if err == nil {
				t.Fatal("want an error")
			}
			for _, want := range []string{tt.want, "the stack was not created",
				"zenfra cloud-integration list --space-id 65f0c0ffee0000000000c001"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error does not contain %q:\n%s", want, err)
				}
			}
			if got := requestLines(api); !reflect.DeepEqual(got, []string{preflightLine}) {
				t.Errorf("requests = %q, want only the preflight", got)
			}
		})
	}
}

// A status the CLI does not know is not repeated: it comes from the server.
func TestStackCreateCloudIntegrationUnknownStatus(t *testing.T) {
	var list map[string]any
	_ = json.Unmarshal([]byte(fixture(t, "cloud_integrations_list.json")), &list)
	list["integrations"].([]any)[0].(map[string]any)["status"] = "zenfra_synthetic_key"
	b, _ := json.Marshal(list)
	api := newTestAPI(t, http.StatusOK, string(b))
	testEnv(t, api.URL)
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_synthetic_key")
	_, _, err := runCLI(t, createAttachArgs(ciID, "read")...)
	if err == nil || !strings.Contains(err.Error(), "is not active") || strings.Contains(err.Error(), "zenfra_synthetic_key") {
		t.Errorf("err = %v", err)
	}
}

// Any failure after the create: exit error, nothing on stdout, the stack ID
// and the steps to check first, then to attach with the requested permission.
func TestStackCreateCloudIntegrationAttachFails(t *testing.T) {
	for _, tt := range []struct {
		name, permission, body string
		status                 int
		hint                   bool
	}{
		{"500", "write", `{"error":"internal","message":"failed to fetch stack for response"}`, 500, false},
		{"409", "write", `{"error":"attachment_exists","message":"attachment already exists"}`, 409, false},
		{"422", "read", `{"error":"integration_not_active","message":"integration is not active"}`, 422, false},
		{"404 not_found", "read", `{"error":"not_found","message":"cloud integration not found"}`, 404, true},
		{"undecodable", "read", `{"id":`, 201, false},
		{"null", "write", "null", 201, false},
		{"empty object", "write", "{}", 201, false},
		{"empty id", "write", attachAnswer(t, map[string]any{"id": ""}), 201, false},
		{"other stack", "write", attachAnswer(t, map[string]any{"stack_id": "65f0c0ffee0000000000d002"}), 201, false},
		{"no write field", "write", attachAnswer(t, map[string]any{"write": nil}), 201, false},
		{"write on a read request", "read", attachAnswer(t, map[string]any{"write": true}), 201, false},
	} {
		for _, format := range []string{"table", "json", "yaml"} {
			t.Run(tt.name+" -o "+format, func(t *testing.T) {
				api := createAttachAPI(t, fixture(t, "cloud_integrations_list.json"), fixture(t, "stack.json"), tt.status, tt.body)
				stdout, stderr, err := runCLI(t, createAttachArgs(ciID, tt.permission, "-o", format)...)
				write := tt.permission == "write"
				checkFirst(t, err, stdout, stderr, tt.permission, true, write)
				for _, want := range []string{"stack " + ciStack + " was created, but the attach of cloud integration " + ciID +
					" failed or could not be confirmed"} {
					if !strings.Contains(stderr, want) {
						t.Errorf("stderr does not contain %q:\n%s", want, stderr)
					}
				}
				if strings.Contains(stderr, "created successfully") {
					t.Errorf("stderr has the success line:\n%s", stderr)
				}
				hint := "zenfra cloud-integration list --space-id 65f0c0ffee0000000000c001"
				if got := strings.Contains(stderr, hint); got != tt.hint {
					t.Errorf("hint shown = %t, want %t:\n%s", got, tt.hint, stderr)
				}
				if got := requestLines(api); !reflect.DeepEqual(got, []string{preflightLine, "POST /api/v1/stacks", attachLine}) {
					t.Errorf("requests = %q", got)
				}
			})
		}
	}
}

// A state mode mismatch stops before the attach.
func TestStackCreateCloudIntegrationStateModeMismatch(t *testing.T) {
	api := createAttachAPI(t, fixture(t, "cloud_integrations_list.json"), stackAnswer(t, `{"mode": "external"}`),
		http.StatusCreated, fixture(t, "cloud_attachment.json"))
	_, stderr, err := runCLI(t, createAttachArgs(ciID, "write")...)
	if err == nil || !strings.Contains(stderr, "Do not run it") {
		t.Errorf("err = %v, stderr:\n%s", err, stderr)
	}
	if got := requestLines(api); !reflect.DeepEqual(got, []string{preflightLine, "POST /api/v1/stacks"}) {
		t.Errorf("requests = %q, want no attach", got)
	}
}

// With the flags, the create must be confirmed before a grant: its own 201
// and a valid stack ID. Else no attach, no success output, no value the
// server sent, and the advice to look for the stack before a new create.
func TestStackCreateCloudIntegrationCreateUnconfirmed(t *testing.T) {
	stackWith := func(id any) string {
		var obj map[string]any
		_ = json.Unmarshal([]byte(fixture(t, "stack.json")), &obj)
		obj["id"] = id
		b, _ := json.Marshal(obj)
		return string(b)
	}
	for _, tt := range []struct {
		name, body, cause string
		status            int
	}{
		{"202", fixture(t, "stack.json"), "unexpected answer: HTTP status 202, not 201", http.StatusAccepted},
		{"200", fixture(t, "stack.json"), "unexpected answer: HTTP status 200, not 201", http.StatusOK},
		{"null", "null", "the answer has no valid stack ID", http.StatusCreated},
		{"empty object", "{}", "the answer has no valid stack ID", http.StatusCreated},
		{"spaces id", stackWith("  "), "the answer has no valid stack ID", http.StatusCreated},
		{"key as id", stackWith("zenfra_synthetic_key"), "the answer has no valid stack ID", http.StatusCreated},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api := newTestAPIFunc(t, func(r apiRequest) (int, string) {
				if r.Method == "GET" {
					return http.StatusOK, fixture(t, "cloud_integrations_list.json")
				}
				return tt.status, tt.body
			})
			testEnv(t, api.URL)
			t.Setenv("ZENFRA_API_TOKEN", "zenfra_synthetic_key")
			stdout, stderr, err := runCLI(t, createAttachArgs(ciID, "write")...)
			if err == nil {
				t.Fatal("want an error")
			}
			for _, want := range []string{"the create of stack \"network\" could not be confirmed: " + tt.cause,
				"no cloud integration was attached", "zenfra stack list --space-id 65f0c0ffee0000000000c001"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error does not contain %q:\n%s", want, err)
				}
			}
			if stdout != "" || strings.Contains(stderr, "created successfully") || strings.Contains(stderr, "Usage:") {
				t.Errorf("stdout %q, stderr:\n%s", stdout, stderr)
			}
			if strings.Contains(stderr, "zenfra_synthetic_key") {
				t.Errorf("stderr shows the key:\n%s", stderr)
			}
			if got := requestLines(api); !reflect.DeepEqual(got, []string{preflightLine, "POST /api/v1/stacks"}) {
				t.Errorf("requests = %q, want no attach", got)
			}
		})
	}
}

// A redirect of the create is not followed, so no other stack gets the grant.
func TestStackCreateCloudIntegrationCreateRedirect(t *testing.T) {
	var after []string
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/v1/cloud/integrations":
			_, _ = w.Write([]byte(fixture(t, "cloud_integrations_list.json")))
		case r.Method == "POST" && r.URL.Path == "/api/v1/stacks":
			http.Redirect(w, r, server.URL+"/api/v1/stacks/65f0c0ffee0000000000d001", http.StatusFound)
		default:
			after = append(after, r.Method+" "+r.URL.Path)
			_, _ = w.Write([]byte(fixture(t, "stack.json")))
		}
	}))
	t.Cleanup(server.Close)
	testEnv(t, server.URL)
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_synthetic_key")
	stdout, _, err := runCLI(t, createAttachArgs(ciID, "write")...)
	if err == nil || !strings.Contains(err.Error(), "could not be confirmed: unexpected answer: HTTP status 302, not 201") {
		t.Errorf("err = %v", err)
	}
	if stdout != "" || len(after) != 0 {
		t.Errorf("stdout %q, requests after the create %q", stdout, after)
	}
}

// An API error of the create keeps today's text: the stack was not created.
func TestStackCreateCloudIntegrationCreateAPIError(t *testing.T) {
	api := newTestAPIFunc(t, func(r apiRequest) (int, string) {
		if r.Method == "GET" {
			return http.StatusOK, fixture(t, "cloud_integrations_list.json")
		}
		return http.StatusBadRequest, `{"error":"invalid_engine","message":"unknown engine"}`
	})
	testEnv(t, api.URL)
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_synthetic_key")
	_, _, err := runCLI(t, createAttachArgs(ciID, "write")...)
	if err == nil || err.Error() != "failed to create stack: API error (400): unknown engine" {
		t.Errorf("err = %v", err)
	}
	if got := requestLines(api); !reflect.DeepEqual(got, []string{preflightLine, "POST /api/v1/stacks"}) {
		t.Errorf("requests = %q", got)
	}
}
