package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// sameAsFixtureList fails unless stdout is the array under key of a list
// fixture, object for object: -o json prints the API objects as they came.
func sameAsFixtureList(t *testing.T, stdout, name, key string) {
	t.Helper()
	var got []any
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not a JSON array: %v\n%s", err, stdout)
	}
	var wrapper map[string]any
	if err := json.Unmarshal([]byte(fixture(t, name)), &wrapper); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, wrapper[key]) {
		t.Errorf("stdout = %v, want the %q array of %s", got, key, name)
	}
}

func TestCloudIntegrationList(t *testing.T) {
	api := writeAPI(t, fixture(t, "cloud_integrations_list.json"))
	stdout, _, err := runCLI(t, "cloud-integration", "list")
	if err != nil {
		t.Fatal(err)
	}
	oneRequest(t, api, "GET", "/api/v1/cloud/integrations", nil)
	if q := api.Requests()[0].Query; q != "" {
		t.Errorf("query = %q, want none", q)
	}
	for _, want := range []string{"65f0c0ffee0000000000ca01", "aws-production", "disabled", "arn:aws:iam::123456789012:role/example"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout does not contain %q:\n%s", want, stdout)
		}
	}
}

func TestCloudIntegrationListSpaceID(t *testing.T) {
	api := writeAPI(t, fixture(t, "cloud_integrations_list.json"))
	if _, _, err := runCLI(t, "cloud-integration", "list", "--space-id", "65f0c0ffee0000000000c001"); err != nil {
		t.Fatal(err)
	}
	oneRequest(t, api, "GET", "/api/v1/cloud/integrations", nil)
	if q := api.Requests()[0].Query; q != "space_id=65f0c0ffee0000000000c001" {
		t.Errorf("query = %q", q)
	}
}

// A script with an empty space variable must not get the list of the whole
// organization; leaving the flag out does.
func TestCloudIntegrationListBlankSpaceID(t *testing.T) {
	for _, blank := range []string{"--space-id=", "--space-id=  "} {
		api := writeAPI(t, fixture(t, "cloud_integrations_list.json"))
		_, _, err := runCLI(t, "cloud-integration", "list", blank)
		noRequest(t, api, err, "--space-id must not be blank")
	}
}

func TestCloudIntegrationListJSONIsRaw(t *testing.T) {
	writeAPI(t, fixture(t, "cloud_integrations_list.json"))
	stdout, _, err := runCLI(t, "cloud-integration", "list", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	sameAsFixtureList(t, stdout, "cloud_integrations_list.json", "integrations")
}

func TestCloudIntegrationListAttachments(t *testing.T) {
	api := writeAPI(t, fixture(t, "cloud_attachments_list.json"))
	stdout, _, err := runCLI(t, "cloud-integration", "list-attachments", "65f0c0ffee0000000000ca01")
	if err != nil {
		t.Fatal(err)
	}
	oneRequest(t, api, "GET", "/api/v1/cloud/integrations/65f0c0ffee0000000000ca01/attachments", nil)
	for _, want := range []string{"65f0c0ffee0000000000cb03", "65f0c0ffee0000000000d002", "@network@write"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout does not contain %q:\n%s", want, stdout)
		}
	}
}

func TestCloudIntegrationListAttachmentsJSONIsRaw(t *testing.T) {
	writeAPI(t, fixture(t, "cloud_attachments_list.json"))
	stdout, _, err := runCLI(t, "cloud-integration", "list-attachments", "65f0c0ffee0000000000ca01", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	sameAsFixtureList(t, stdout, "cloud_attachments_list.json", "attachments")
}

func TestCloudIntegrationListAttachmentsNeedsID(t *testing.T) {
	api := writeAPI(t, fixture(t, "cloud_attachments_list.json"))
	_, _, err := runCLI(t, "cloud-integration", "list-attachments")
	noRequest(t, api, err, "accepts 1 arg(s)")
	for _, blank := range []string{"", "  "} {
		_, _, err = runCLI(t, "cloud-integration", "list-attachments", blank)
		noRequest(t, api, err, "integration ID must not be blank")
	}
}

const (
	ciID    = "65f0c0ffee0000000000ca01"
	ciStack = "65f0c0ffee0000000000d001"
	ciPath  = "/api/v1/cloud/integrations/" + ciID + "/attachments"
)

// attachAnswer is the attach fixture with fields set or, for a nil value, removed.
func attachAnswer(t *testing.T, change map[string]any) string {
	t.Helper()
	var obj map[string]any
	if err := json.Unmarshal([]byte(fixture(t, "cloud_attachment.json")), &obj); err != nil {
		t.Fatal(err)
	}
	for k, v := range change {
		if v == nil {
			delete(obj, k)
		} else {
			obj[k] = v
		}
	}
	b, _ := json.Marshal(obj)
	return string(b)
}

// statusAPI answers every request with status and body, with a synthetic key.
func statusAPI(t *testing.T, status int, body string) *testAPI {
	t.Helper()
	api := newTestAPI(t, status, body)
	testEnv(t, api.URL)
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_synthetic_key")
	return api
}

// checkFirst fails unless err gives the steps to check, then to attach again
// with the requested permission, and stdout is empty and no usage is printed.
func checkFirst(t *testing.T, err error, stdout, stderr, permission string, read, write bool) {
	t.Helper()
	if err == nil {
		t.Fatal("want an error")
	}
	msg := err.Error()
	for _, want := range []string{
		"zenfra cloud-integration list-attachments " + ciID,
		"stack " + ciStack,
		fmt.Sprintf("Read %t, Write %t", read, write),
		"zenfra cloud-integration attach " + ciID + " --stack-id " + ciStack + " --permission " + permission,
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("error does not contain %q:\n%s", want, msg)
		}
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want nothing", stdout)
	}
	if strings.Contains(stderr, "Usage:") {
		t.Errorf("stderr has the usage:\n%s", stderr)
	}
}

func TestCloudIntegrationAttach(t *testing.T) {
	for _, tt := range []struct {
		permission string
		write      bool
	}{{"read", false}, {"write", true}} {
		t.Run(tt.permission, func(t *testing.T) {
			api := statusAPI(t, http.StatusCreated, attachAnswer(t, map[string]any{"write": tt.write}))
			stdout, _, err := runCLI(t, "cloud-integration", "attach", ciID, "--stack-id", ciStack, "--permission", tt.permission)
			if err != nil {
				t.Fatal(err)
			}
			oneRequest(t, api, "POST", ciPath, map[string]any{"stack_id": ciStack, "read": true, "write": tt.write})
			for _, want := range []string{"Attachment ID: 65f0c0ffee0000000000cb01", fmt.Sprintf("Write: %t", tt.write)} {
				if !strings.Contains(stdout, want) {
					t.Errorf("stdout does not contain %q:\n%s", want, stdout)
				}
			}
		})
	}
}

func TestCloudIntegrationAttachJSONIsRaw(t *testing.T) {
	statusAPI(t, http.StatusCreated, fixture(t, "cloud_attachment.json"))
	stdout, _, err := runCLI(t, "cloud-integration", "attach", ciID, "--stack-id", ciStack, "--permission", "write", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	_ = json.Unmarshal([]byte(fixture(t, "cloud_attachment.json")), &want)
	if got := decodeOnly(t, stdout); !reflect.DeepEqual(got, want) {
		t.Errorf("stdout = %v, want the API object", got)
	}
}

// No default permission and exact values only; blank IDs are refused too.
func TestCloudIntegrationAttachRefusedBeforeRequest(t *testing.T) {
	for _, tt := range []struct {
		name string
		args []string
		want string
	}{
		{"no permission", []string{ciID, "--stack-id", ciStack}, "--permission must be read or write"},
		{"empty", []string{ciID, "--stack-id", ciStack, "--permission", ""}, "--permission must be read or write"},
		{"spaces", []string{ciID, "--stack-id", ciStack, "--permission", "  "}, "--permission must be read or write"},
		{"leading space", []string{ciID, "--stack-id", ciStack, "--permission", " write"}, "--permission must be read or write"},
		{"capital", []string{ciID, "--stack-id", ciStack, "--permission", "Write"}, "--permission must be read or write"},
		{"admin", []string{ciID, "--stack-id", ciStack, "--permission", "admin"}, "--permission must be read or write"},
		{"no stack", []string{ciID, "--permission", "read"}, "--stack-id must not be blank"},
		{"blank stack", []string{ciID, "--stack-id", "  ", "--permission", "read"}, "--stack-id must not be blank"},
		{"blank integration", []string{" ", "--stack-id", ciStack, "--permission", "read"}, "integration ID must not be blank"},
		{"no integration", []string{"--stack-id", ciStack, "--permission", "read"}, "accepts 1 arg(s)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api := writeAPI(t, fixture(t, "cloud_attachment.json"))
			_, _, err := runCLI(t, append([]string{"cloud-integration", "attach"}, tt.args...)...)
			noRequest(t, api, err, tt.want)
		})
	}
}

// A 201 that decodes is not enough: the answer must name the attachment, the
// integration, the stack and exactly the requested pair.
func TestCloudIntegrationAttachUnconfirmed(t *testing.T) {
	for _, tt := range []struct {
		name, permission, body, cause string
		read, write                   bool
	}{
		{"null", "write", "null", "the answer has no valid attachment ID", true, true},
		{"empty object", "write", "{}", "the answer has no valid attachment ID", true, true},
		{"empty id", "write", attachAnswer(t, map[string]any{"id": ""}), "the answer has no valid attachment ID", true, true},
		{"spaces id", "write", attachAnswer(t, map[string]any{"id": "  "}), "the answer has no valid attachment ID", true, true},
		{"key as id", "write", attachAnswer(t, map[string]any{"id": "zenfra_synthetic_key"}), "the answer has no valid attachment ID", true, true},
		{"23 hex", "write", attachAnswer(t, map[string]any{"id": "65f0c0ffee0000000000cb0"}), "the answer has no valid attachment ID", true, true},
		{"other stack", "write", attachAnswer(t, map[string]any{"stack_id": "65f0c0ffee0000000000d002"}),
			"the answer names another stack", true, true},
		{"other integration", "write", attachAnswer(t, map[string]any{"integration_id": "65f0c0ffee0000000000ca02"}),
			"the answer names another integration", true, true},
		{"no write field", "write", attachAnswer(t, map[string]any{"write": nil}), "the answer does not give both read and write", true, true},
		{"write on a read request", "read", attachAnswer(t, map[string]any{"write": true}),
			"the answer grants Read true, Write true", true, false},
		{"undecodable", "read", `{"id":`, "failed to parse attachment response", true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			statusAPI(t, http.StatusCreated, tt.body)
			stdout, stderr, err := runCLI(t, "cloud-integration", "attach", ciID, "--stack-id", ciStack, "--permission", tt.permission)
			checkFirst(t, err, stdout, stderr, tt.permission, tt.read, tt.write)
			want := "failed or could not be confirmed: " + tt.cause
			if err != nil && !strings.Contains(err.Error(), want) {
				t.Errorf("error does not contain %q:\n%s", want, err)
			}
		})
	}
}

// A status other than 201 does not confirm the attach, even with a matching answer.
func TestCloudIntegrationAttachOtherStatus(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusAccepted} {
		statusAPI(t, status, fixture(t, "cloud_attachment.json"))
		stdout, stderr, err := runCLI(t, "cloud-integration", "attach", ciID, "--stack-id", ciStack, "--permission", "write")
		checkFirst(t, err, stdout, stderr, "write", true, true)
		want := fmt.Sprintf("could not be confirmed: unexpected answer: HTTP status %d, not 201", status)
		if err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("error does not contain %q:\n%s", want, err)
		}
	}
}

// The answer is server-controlled: a mismatch names the field, never its value,
// so a key that a server echoes there never reaches the terminal.
func TestCloudIntegrationAttachMismatchHidesValue(t *testing.T) {
	for _, field := range []string{"stack_id", "integration_id", "id"} {
		statusAPI(t, http.StatusCreated, attachAnswer(t, map[string]any{field: "zenfra_synthetic_key"}))
		_, stderr, err := runCLI(t, "cloud-integration", "attach", ciID, "--stack-id", ciStack, "--permission", "write")
		if err == nil {
			t.Fatalf("%s: want an error", field)
		}
		if strings.Contains(err.Error(), "zenfra_synthetic_key") || strings.Contains(stderr, "zenfra_synthetic_key") {
			t.Errorf("%s: the key is shown:\n%s\n%s", field, err, stderr)
		}
	}
}

// The API parses IDs as hex and answers in lower case.
func TestCloudIntegrationAttachUpperCaseIDs(t *testing.T) {
	statusAPI(t, http.StatusCreated, fixture(t, "cloud_attachment.json"))
	stdout, _, err := runCLI(t, "cloud-integration", "attach", strings.ToUpper(ciID),
		"--stack-id", strings.ToUpper(ciStack), "--permission", "write")
	if err != nil {
		t.Fatalf("attach with upper-case IDs: %v", err)
	}
	if !strings.Contains(stdout, "Attachment ID: 65f0c0ffee0000000000cb01") {
		t.Errorf("stdout:\n%s", stdout)
	}
}

// Only a 404 not_found gets the hint; it is chosen by the code, not the text.
func TestCloudIntegrationAttachAPIErrors(t *testing.T) {
	const hint = "zenfra cloud-integration list --space-id <the stack's space ID>"
	for _, tt := range []struct {
		name, body, message string
		status              int
		hint                bool
	}{
		{"not found", `{"error":"not_found","message":"cloud integration not found"}`, "API error (404): cloud integration not found", 404, true},
		{"stack not found", `{"error":"stack_not_found","message":"stack not found"}`, "API error (404): stack not found", 404, false},
		{"exists", `{"error":"attachment_exists","message":"attachment already exists"}`, "API error (409): attachment already exists", 409, false},
		{"not active", `{"error":"integration_not_active","message":"integration is not active"}`, "API error (422): integration is not active", 422, false},
		{"not found text, other code", `{"error":"other","message":"cloud integration not found"}`, "API error (404): cloud integration not found", 404, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			statusAPI(t, tt.status, tt.body)
			stdout, stderr, err := runCLI(t, "cloud-integration", "attach", ciID, "--stack-id", ciStack, "--permission", "read")
			checkFirst(t, err, stdout, stderr, "read", true, false)
			if err == nil {
				return
			}
			if !strings.Contains(err.Error(), tt.message) {
				t.Errorf("error does not contain %q:\n%s", tt.message, err)
			}
			if got := strings.Contains(err.Error(), hint); got != tt.hint {
				t.Errorf("hint shown = %t, want %t:\n%s", got, tt.hint, err)
			}
		})
	}
}

func TestCloudIntegrationAttach403KeepsRoleHint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", `Bearer error="insufficient_scope", scope="role:admin"`)
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"insufficient_role","message":"insufficient permissions"}`))
	}))
	t.Cleanup(server.Close)
	testEnv(t, server.URL)
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_synthetic_key")
	_, _, err := runCLI(t, "cloud-integration", "attach", ciID, "--stack-id", ciStack, "--permission", "read")
	if err == nil || !strings.Contains(err.Error(), "at least the Admin role") {
		t.Errorf("err = %v, want the role hint", err)
	}
}

// detachAPI answers the attachment list with list and a DELETE with 204.
func detachAPI(t *testing.T, list string) *testAPI {
	t.Helper()
	api := newTestAPIFunc(t, func(r apiRequest) (int, string) {
		if r.Method == "DELETE" {
			return http.StatusNoContent, ""
		}
		return http.StatusOK, list
	})
	testEnv(t, api.URL)
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_synthetic_key")
	return api
}

func TestCloudIntegrationDetach(t *testing.T) {
	for _, tt := range []struct{ name, integration, stack string }{
		{"lower case", ciID, "65f0c0ffee0000000000d002"},
		{"upper case", strings.ToUpper(ciID), strings.ToUpper("65f0c0ffee0000000000d002")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api := detachAPI(t, fixture(t, "cloud_attachments_list.json"))
			stdout, stderr, err := runCLI(t, "cloud-integration", "detach", tt.integration, "--stack-id", tt.stack)
			if err != nil {
				t.Fatal(err)
			}
			reqs := api.Requests()
			base := "/api/v1/cloud/integrations/" + tt.integration + "/attachments"
			if len(reqs) != 2 || reqs[0].Method != "GET" || reqs[0].Path != base ||
				reqs[1].Method != "DELETE" || reqs[1].Path != base+"/65f0c0ffee0000000000cb02" {
				t.Errorf("requests = %+v, want GET %s then DELETE of attachment cb02", reqs, base)
			}
			if stdout != "" || !strings.Contains(stderr, "Cloud integration "+tt.integration+" detached from stack "+tt.stack) {
				t.Errorf("stdout %q, stderr %q", stdout, stderr)
			}
		})
	}
}

// A DELETE answered with another status than 204 is not a detach.
func TestCloudIntegrationDetachOtherStatus(t *testing.T) {
	api := newTestAPIFunc(t, func(r apiRequest) (int, string) {
		if r.Method == "DELETE" {
			return http.StatusAccepted, ""
		}
		return http.StatusOK, fixture(t, "cloud_attachments_list.json")
	})
	testEnv(t, api.URL)
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_synthetic_key")
	_, stderr, err := runCLI(t, "cloud-integration", "detach", ciID, "--stack-id", "65f0c0ffee0000000000d002")
	want := "unexpected answer: HTTP status 202, not 204"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v, want %q", err, want)
	}
	if strings.Contains(stderr, "detached from stack") {
		t.Errorf("stderr says detached:\n%s", stderr)
	}
}

// A server-supplied attachment ID that is not one path segment stops the
// detach before the DELETE, and the error never shows it.
func TestCloudIntegrationDetachBadAttachmentID(t *testing.T) {
	var list map[string]any
	_ = json.Unmarshal([]byte(fixture(t, "cloud_attachments_list.json")), &list)
	list["attachments"].([]any)[1].(map[string]any)["id"] = "bad/zenfra_synthetic_key"
	b, _ := json.Marshal(list)
	api := detachAPI(t, string(b))
	_, stderr, err := runCLI(t, "cloud-integration", "detach", ciID, "--stack-id", "65f0c0ffee0000000000d002")
	if err == nil || !strings.Contains(err.Error(), "invalid ID") {
		t.Fatalf("err = %v, want an invalid ID error", err)
	}
	if strings.Contains(err.Error(), "zenfra_synthetic_key") || strings.Contains(stderr, "zenfra_synthetic_key") {
		t.Errorf("the key is shown:\n%s\n%s", err, stderr)
	}
	if reqs := api.Requests(); len(reqs) != 1 || reqs[0].Method != "GET" {
		t.Errorf("requests = %+v, want only the GET", reqs)
	}
}

// A DELETE answered with a redirect is not followed and is not a detach.
func TestCloudIntegrationDetachRedirect(t *testing.T) {
	var deletes, other int
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/other":
			other++
			w.WriteHeader(http.StatusNoContent)
		case r.Method == "DELETE":
			deletes++
			http.Redirect(w, r, server.URL+"/other", http.StatusFound)
		default:
			_, _ = w.Write([]byte(fixture(t, "cloud_attachments_list.json")))
		}
	}))
	t.Cleanup(server.Close)
	testEnv(t, server.URL)
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_synthetic_key")
	_, stderr, err := runCLI(t, "cloud-integration", "detach", ciID, "--stack-id", "65f0c0ffee0000000000d002")
	if err == nil || !strings.Contains(err.Error(), "unexpected answer: HTTP status 302, not 204") {
		t.Errorf("err = %v", err)
	}
	if deletes != 1 || other != 0 || strings.Contains(stderr, "detached from stack") {
		t.Errorf("deletes %d, follow-up requests %d, stderr:\n%s", deletes, other, stderr)
	}
}

func TestCloudIntegrationDetachNoMatch(t *testing.T) {
	for _, tt := range []struct{ name, list string }{
		{"other stacks", fixture(t, "cloud_attachments_list.json")},
		{"empty list", `{"attachments":[],"total":0}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api := detachAPI(t, tt.list)
			_, _, err := runCLI(t, "cloud-integration", "detach", ciID, "--stack-id", "65f0c0ffee0000000000d009")
			want := "no attachment of integration " + ciID + " to stack 65f0c0ffee0000000000d009"
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("err = %v, want %q", err, want)
			}
			if reqs := api.Requests(); len(reqs) != 1 || reqs[0].Method != "GET" {
				t.Errorf("requests = %+v, want only the GET", reqs)
			}
		})
	}
}

func TestCloudIntegrationDetachRefusedBeforeRequest(t *testing.T) {
	for _, tt := range []struct {
		name string
		args []string
		want string
	}{
		{"no stack", []string{ciID}, "--stack-id must not be blank"},
		{"blank stack", []string{ciID, "--stack-id", " "}, "--stack-id must not be blank"},
		{"blank integration", []string{"", "--stack-id", ciStack}, "integration ID must not be blank"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api := detachAPI(t, fixture(t, "cloud_attachments_list.json"))
			_, _, err := runCLI(t, append([]string{"cloud-integration", "detach"}, tt.args...)...)
			noRequest(t, api, err, tt.want)
		})
	}
}
