package cmd

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// writeAPI answers every request with body and gives the command a synthetic key.
func writeAPI(t *testing.T, body string) *testAPI {
	t.Helper()
	api := newTestAPI(t, http.StatusOK, body)
	testEnv(t, api.URL)
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_synthetic_key")
	return api
}

// oneRequest fails unless exactly one request with this method, path and body was sent.
func oneRequest(t *testing.T, api *testAPI, method, path string, body map[string]any) {
	t.Helper()
	reqs := api.Requests()
	if len(reqs) != 1 || reqs[0].Method != method || reqs[0].Path != path || !reflect.DeepEqual(reqs[0].Body, body) {
		t.Errorf("requests = %+v, want one %s %s %v", reqs, method, path, body)
	}
}

// noRequest fails unless the command returned an error and sent nothing.
func noRequest(t *testing.T, api *testAPI, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v, want %q", err, want)
	}
	if n := len(api.Requests()); n != 0 {
		t.Errorf("sent %d requests, want 0", n)
	}
}

func TestBundleCreate(t *testing.T) {
	api := writeAPI(t, fixture(t, "bundle.json"))
	stdout, _, err := runCLI(t, "bundle", "create", "--name", "AWS credentials", "--slug", "aws-credentials", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	decodeOnly(t, stdout)
	oneRequest(t, api, "POST", "/api/v1/bundles", map[string]any{"name": "AWS credentials", "slug": "aws-credentials", "description": ""})
}

func TestBundleCreateNeedsSlug(t *testing.T) {
	api := writeAPI(t, fixture(t, "bundle.json"))
	_, _, err := runCLI(t, "bundle", "create", "--name", "AWS credentials")
	noRequest(t, api, err, `"slug"`)
}

func TestBundleCreateRemovedFlags(t *testing.T) {
	for _, flag := range []string{"--type", "--env", "--file"} {
		api := writeAPI(t, fixture(t, "bundle.json"))
		_, _, err := runCLI(t, "bundle", "create", "--name", "n", "--slug", "s", flag, "x")
		noRequest(t, api, err, "unknown flag: "+flag)
	}
}

func TestBundleUpdateEmptyDescription(t *testing.T) {
	api := writeAPI(t, fixture(t, "bundle_update.json"))
	stdout, _, err := runCLI(t, "bundle", "update", "b1", "--description", "", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	if out := decodeOnly(t, stdout); out["message"] != "bundle updated successfully" {
		t.Errorf("stdout = %v, want the acknowledgment", out)
	}
	oneRequest(t, api, "PUT", "/api/v1/bundles/b1", map[string]any{"description": ""})
}

func TestBundleUpdateNeedsDescription(t *testing.T) {
	api := writeAPI(t, fixture(t, "bundle_update.json"))
	_, _, err := runCLI(t, "bundle", "update", "b1")
	noRequest(t, api, err, `"description"`)
}

func TestBundleUpdateRemovedFlags(t *testing.T) {
	for _, flag := range []string{"--name", "--env", "--file"} {
		api := writeAPI(t, fixture(t, "bundle_update.json"))
		_, _, err := runCLI(t, "bundle", "update", "b1", "--description", "d", flag, "x")
		noRequest(t, api, err, "unknown flag: "+flag)
	}
}

func TestBundleUpdateTablePrintsMessage(t *testing.T) {
	writeAPI(t, fixture(t, "bundle_update.json"))
	stdout, _, err := runCLI(t, "bundle", "update", "b1", "-d", "new")
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "bundle updated successfully\n" {
		t.Errorf("stdout = %q, want the API message", stdout)
	}
}
