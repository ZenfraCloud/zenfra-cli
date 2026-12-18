package cmd

import (
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../internal/apiclient/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// runAPI answers GET /runs/<id> with a run and every other request with body.
func runAPI(t *testing.T, body string) *testAPI {
	t.Helper()
	api := newTestAPIFunc(t, func(r apiRequest) (int, string) {
		if r.Method == "GET" {
			return http.StatusOK, fixture(t, "run.json")
		}
		return http.StatusOK, body
	})
	testEnv(t, api.URL)
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_synthetic_key")
	return api
}

// decodeOnly fails unless stdout is exactly one JSON object.
func decodeOnly(t *testing.T, stdout string) map[string]any {
	t.Helper()
	var v map[string]any
	dec := json.NewDecoder(strings.NewReader(stdout))
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if dec.More() {
		t.Fatalf("stdout has more than one JSON value:\n%s", stdout)
	}
	return v
}

func TestRunCreateJSON(t *testing.T) {
	api := runAPI(t, fixture(t, "run_create.json"))

	stdout, stderr, err := runCLI(t, "run", "create", "--stack-id", "s1", "--type", "TRACKED",
		"--variable", "TF_VAR_list=a,b", "-v", "TF_VAR_x=1", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	out := decodeOnly(t, stdout)
	if out["run_id"] != "65f0c0ffee0000000000f002" || out["requires_approval"] != true {
		t.Errorf("stdout = %v", out)
	}
	if !strings.Contains(stderr, "65f0c0ffee0000000000f002") {
		t.Errorf("stderr = %q, want the run id", stderr)
	}
	reqs := api.Requests()
	if len(reqs) != 1 || reqs[0].Method != "POST" || reqs[0].Path != "/api/v1/runs" {
		t.Fatalf("requests = %+v", reqs)
	}
	want := map[string]any{"type": "TRACKED", "stack_id": "s1",
		"runtime_variables": map[string]any{"TF_VAR_list": "a,b", "TF_VAR_x": "1"}}
	if !reflect.DeepEqual(reqs[0].Body, want) {
		t.Errorf("body = %v, want %v", reqs[0].Body, want)
	}
}

func TestRunCreateTable(t *testing.T) {
	runAPI(t, fixture(t, "run_create.json"))
	stdout, _, err := runCLI(t, "run", "create", "--stack-id", "s1", "--type", "PROPOSED")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"65f0c0ffee0000000000f002", "Requires Approval: true"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout does not contain %q:\n%s", want, stdout)
		}
	}
}

func TestRunCreateRefusesBadVariable(t *testing.T) {
	api := runAPI(t, fixture(t, "run_create.json"))
	// A malformed pair can hold a secret: the error must not repeat it.
	for _, v := range []string{"s3cr3t-novalue", "=s3cr3t-value", " =s3cr3t-value"} {
		_, stderr, err := runCLI(t, "run", "create", "--stack-id", "s1", "--type", "TASK", "--variable", v)
		if err == nil {
			t.Errorf("--variable %q: want an error", v)
			continue
		}
		if strings.Contains(err.Error()+stderr, "s3cr3t") {
			t.Errorf("--variable %q: the error repeats the value: %v", v, err)
		}
	}
	if n := len(api.Requests()); n != 0 {
		t.Errorf("sent %d requests, want 0", n)
	}
}

func TestRunCreateHasNoGitRef(t *testing.T) {
	runAPI(t, fixture(t, "run_create.json"))
	_, _, err := runCLI(t, "run", "create", "--stack-id", "s1", "--type", "TASK", "--git-ref", "main")
	if err == nil || !strings.Contains(err.Error(), "unknown flag: --git-ref") {
		t.Errorf("err = %v, want unknown flag: --git-ref", err)
	}
}

func TestRunApprove(t *testing.T) {
	cases := []struct {
		name, fixture, want string
	}{
		{"partial", "run_approve_partial.json", "Approval 1 of 2 recorded, run still AWAITING_APPROVAL"},
		{"quorum", "run_approve_quorum.json", "status is now APPLYING"},
	}
	for _, c := range cases {
		for _, verb := range []string{"approve", "confirm"} {
			api := runAPI(t, fixture(t, c.fixture))
			stdout, stderr, err := runCLI(t, "run", verb, "65f0c0ffee0000000000f001", "-o", "json")
			if err != nil {
				t.Fatalf("%s %s: %v", c.name, verb, err)
			}
			decodeOnly(t, stdout)
			if !strings.Contains(stderr, c.want) {
				t.Errorf("%s %s: stderr = %q, want %q", c.name, verb, stderr, c.want)
			}
			reqs := api.Requests()
			if len(reqs) != 1 || reqs[0].Method != "POST" || reqs[0].Path != "/api/v1/runs/65f0c0ffee0000000000f001/approve" {
				t.Errorf("%s %s: requests = %+v", c.name, verb, reqs)
			}
		}
	}
}

func TestRunCancel(t *testing.T) {
	cases := []struct {
		name, body, want string
	}{
		// grace_deadline is not the time the run stops, so the message prints no time.
		{"requested", fixture(t, "run_cancel_requested.json"),
			"Cancellation requested for run 65f0c0ffee0000000000f001. To check its status, run 'zenfra run get 65f0c0ffee0000000000f001'."},
		{"immediate", fixture(t, "run_cancel_immediate.json"), "cancelled"},
		{"already cancelled", `{"run_id":"r1","status":"CANCELLING","action":"already_cancelled"}`, "Cancellation was already requested"},
		{"already terminal", `{"run_id":"r1","status":"FINISHED","action":"already_terminal"}`, "already finished"},
	}
	for _, c := range cases {
		api := runAPI(t, c.body)
		stdout, stderr, err := runCLI(t, "run", "cancel", "65f0c0ffee0000000000f001", "--yes", "-o", "json")
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		decodeOnly(t, stdout)
		if !strings.Contains(stderr, c.want) {
			t.Errorf("%s: stderr = %q, want %q", c.name, stderr, c.want)
		}
		if strings.Contains(stderr, "2026-12-10T12:11:00Z") {
			t.Errorf("%s: stderr = %q shows grace_deadline as a stop time", c.name, stderr)
		}
		reqs := api.Requests()
		if len(reqs) != 2 || reqs[1].Method != "POST" || reqs[1].Path != "/api/v1/runs/65f0c0ffee0000000000f001/cancel" {
			t.Errorf("%s: requests = %+v", c.name, reqs)
		}
	}
}

// Success banners go to stderr, so -o json keeps stdout parseable.
func TestBannersGoToStderr(t *testing.T) {
	api := newTestAPI(t, http.StatusOK, fixture(t, "space.json"))
	testEnv(t, api.URL)
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_synthetic_key")

	stdout, stderr, err := runCLI(t, "space", "create", "--name", "Production", "--slug", "production", "--parent-id", "p1", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	decodeOnly(t, stdout)
	if !strings.Contains(stderr, "created") {
		t.Errorf("stderr = %q, want the success banner", stderr)
	}
}

func TestRunLogsPrintsRawText(t *testing.T) {
	const logs = "Initializing...\n{\"not\":\"json\"}\nno newline at end"
	api := newTestAPI(t, http.StatusOK, logs)
	testEnv(t, api.URL)
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_synthetic_key")

	for _, args := range [][]string{{"run", "logs", "r1"}, {"run", "logs", "r1", "-o", "json"}} {
		stdout, _, err := runCLI(t, args...)
		if err != nil {
			t.Fatal(err)
		}
		if stdout != logs {
			t.Errorf("%v: stdout = %q, want the raw logs", args, stdout)
		}
	}
}

// The API has no plan-output or artifact download for a user.
func TestRunHasNoCommandsWithoutAPI(t *testing.T) {
	for _, c := range runCmd.Commands() {
		if c.Name() == "plan-output" || c.Name() == "download-artifact" {
			t.Errorf("run %s exists, but the API has no endpoint for it", c.Name())
		}
	}
}

// The worker runs no custom command for a TASK run yet, so the help must not promise one.
func TestRunCreateHelpSaysTaskIsReserved(t *testing.T) {
	help := runCreateCmd.Long + runCreateCmd.Flags().Lookup("type").Usage
	if strings.Contains(help, "run a command") {
		t.Errorf("help promises that TASK runs a command:\n%s", help)
	}
	for _, want := range []string{"TASK      reserved: custom task commands are not supported yet", "TASK (reserved)"} {
		if !strings.Contains(help, want) {
			t.Errorf("help does not contain %q:\n%s", want, help)
		}
	}
}

// A destroy run plans first and waits for approval (zenfra-cloud destroy
// approval), so neither help may say it destroys at once.
func TestRunHelpDescribesTheDestroyFlow(t *testing.T) {
	create := runCreateCmd.Long
	want := "DESTROY   plan the destruction of the stack's resources, wait for approval, then destroy"
	if !strings.Contains(create, want) {
		t.Errorf("run create help does not contain %q:\n%s", want, create)
	}
	if !strings.Contains(create, "nothing to destroy finishes without approval") {
		t.Errorf("run create help does not say an empty destroy needs no approval:\n%s", create)
	}
	if !strings.Contains(runApproveCmd.Long, "DESTROY run") {
		t.Errorf("run approve help does not mention destroy runs:\n%s", runApproveCmd.Long)
	}
}
