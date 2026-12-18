package cmd

import (
	"strings"
	"testing"
)

func TestStackCreate(t *testing.T) {
	api := writeAPI(t, fixture(t, "stack.json"))
	_, _, err := runCLI(t, "stack", "create", "--name", "network", "--space-id", "c1",
		"--engine", "opentofu", "--engine-version", "1.8.0", "--git-repository", "https://git.example.test/infra.git",
		"--git-path", "network")
	if err != nil {
		t.Fatal(err)
	}
	oneRequest(t, api, "POST", "/api/v1/stacks", map[string]any{
		"space_id": "c1", "name": "network",
		"iac": map[string]any{"engine": "opentofu", "version": "1.8.0"},
		"source": map[string]any{"type": "raw_git", "raw_git": map[string]any{
			"url": "https://git.example.test/infra.git", "path": "network",
			"ref": map[string]any{"type": "branch", "name": "main"},
		}},
	})
}

func TestStackCreateSlugPoolBranch(t *testing.T) {
	api := writeAPI(t, fixture(t, "stack.json"))
	_, _, err := runCLI(t, "stack", "create", "--name", "network", "--space-id", "c1", "--slug", "net",
		"--worker-pool-id", "e1", "--engine", "terraform", "--engine-version", "1.9.0",
		"--git-repository", "https://git.example.test/infra.git", "--git-branch", "release")
	if err != nil {
		t.Fatal(err)
	}
	oneRequest(t, api, "POST", "/api/v1/stacks", map[string]any{
		"space_id": "c1", "name": "network", "slug": "net", "worker_pool_id": "e1",
		"iac": map[string]any{"engine": "terraform", "version": "1.9.0"},
		"source": map[string]any{"type": "raw_git", "raw_git": map[string]any{
			"url": "https://git.example.test/infra.git", "ref": map[string]any{"type": "branch", "name": "release"},
		}},
	})
}

func TestStackCreateNeedsEngine(t *testing.T) {
	base := []string{"stack", "create", "--name", "n", "--space-id", "c1", "--git-repository", "https://git.example.test/r.git"}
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
	_, _, err := runCLI(t, "stack", "create", "--name", "n", "--space-id", "c1", "--engine", "opentofu",
		"--engine-version", "1.8.0", "--git-repository", "https://git.example.test/r.git", "--description", "x")
	noRequest(t, api, err, "unknown flag: --description")
}

// The server validates the repository URL; the CLI sends it and shows the API error.
func TestStackCreateSendsURLUnchecked(t *testing.T) {
	api := writeAPI(t, fixture(t, "stack.json"))
	if _, _, err := runCLI(t, "stack", "create", "--name", "n", "--space-id", "c1", "--engine", "opentofu",
		"--engine-version", "1.8.0", "--git-repository", "git@git.example.test:org/r.git"); err != nil {
		t.Fatal(err)
	}
	if n := len(api.Requests()); n != 1 {
		t.Errorf("sent %d requests, want 1", n)
	}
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
	noRequest(t, api, err, "--name or --worker-pool-id")
}

func TestStackUpdateRemovedFlags(t *testing.T) {
	for _, flag := range []string{"--description", "--git-repository", "--git-branch", "--git-path"} {
		api := writeAPI(t, fixture(t, "stack.json"))
		_, _, err := runCLI(t, "stack", "update", "d1", "--name", "n", flag, "x")
		noRequest(t, api, err, "unknown flag: "+flag)
	}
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
			args := []string{"stack", "create"}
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
