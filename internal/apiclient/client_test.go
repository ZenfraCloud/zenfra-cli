// Unit tests for API client functionality.
// Tests HTTP request construction and response handling.

package apiclient

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/ZenfraCloud/zenfra-cli/internal/auth"
	"github.com/ZenfraCloud/zenfra-cli/internal/config"
	"github.com/ZenfraCloud/zenfra-cli/pkg/types"
	"github.com/spf13/viper"
)

func TestNewClient(t *testing.T) {
	config.InitDefaults()

	client := New()
	if client == nil {
		t.Fatal("Expected non-nil client")
	}

	if client.httpClient == nil {
		t.Fatal("Expected non-nil HTTP client")
	}

	if client.baseURL == "" {
		t.Fatal("Expected non-empty base URL")
	}
}

func TestDoRequestSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}))
	defer server.Close()

	client := &Client{
		httpClient: &http.Client{},
		baseURL:    server.URL,
	}

	data, err := client.DoRequest("GET", "/test", nil)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	var response map[string]string
	if err := json.Unmarshal(data, &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response["status"] != "ok" {
		t.Errorf("Expected status 'ok', got %s", response["status"])
	}
}

func TestDoRequestError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"code":"invalid_argument","message":"Bad request"}`))
	}))
	defer server.Close()

	client := &Client{
		httpClient: &http.Client{},
		baseURL:    server.URL,
	}

	_, err := client.DoRequest("GET", "/test", nil)
	if err == nil {
		t.Fatal("Expected error for 400 status code")
	}

	expectedMsg := "API error (400): Bad request"
	if err.Error() != expectedMsg {
		t.Errorf("Expected error message %s, got %s", expectedMsg, err.Error())
	}
}

func TestDoRequestWithBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("Expected Content-Type application/json, got %s", r.Header.Get("Content-Type"))
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "created"})
	}))
	defer server.Close()

	client := &Client{
		httpClient: &http.Client{},
		baseURL:    server.URL,
	}

	requestBody := map[string]string{"name": "test"}
	data, err := client.DoRequest("POST", "/test", requestBody)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	var response map[string]string
	if err := json.Unmarshal(data, &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response["status"] != "created" {
		t.Errorf("Expected status 'created', got %s", response["status"])
	}
}

// The fixture is a GET /organizations/current answer.
func TestGetOrganizationDetails(t *testing.T) {
	var method, path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		_, _ = w.Write([]byte(readFixture(t, "organization_current.json")))
	}))
	defer server.Close()

	org, err := NewWithToken("zenfra_synthetic_key").withBaseURL(server.URL).GetOrganizationDetails()
	if err != nil {
		t.Fatal(err)
	}
	if method != "GET" || path != "/api/v1/organizations/current" {
		t.Errorf("request = %s %s, want GET /api/v1/organizations/current", method, path)
	}
	if org.ID != "65f0c0ffee0000000000b001" || org.Name != "Example Org" || org.Slug != "example-org" {
		t.Errorf("organization = %+v", org)
	}
	if org.Billing == nil || org.Billing.Plan != "growth" {
		t.Errorf("billing = %+v, want plan growth", org.Billing)
	}
	if org.CreatedAt.Year() != 2026 || org.UpdatedAt.Month() != 11 {
		t.Errorf("created_at = %v, updated_at = %v", org.CreatedAt, org.UpdatedAt)
	}
}

// captureStdout returns what fn writes to os.Stdout.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = orig }()
	fn()
	_ = w.Close()
	out, _ := io.ReadAll(r)
	return string(out)
}

func TestRequestSendsUserAgent(t *testing.T) {
	orig := Version
	Version = "v1.2.3"
	t.Cleanup(func() { Version = orig })

	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	client := &Client{httpClient: &http.Client{}, baseURL: server.URL}
	if _, err := client.DoRequest("GET", "/test", nil); err != nil {
		t.Fatal(err)
	}

	want := "zenfra-cli/v1.2.3 (" + runtime.GOOS + "/" + runtime.GOARCH + ")"
	if got != want {
		t.Errorf("User-Agent = %q, want %q", got, want)
	}
}

// The warning is once for each command: a command can make more than one client.
func TestDeprecationHeaderWarnsOnceOnStderr(t *testing.T) {
	var errBuf bytes.Buffer
	origStderr := stderr
	stderr = &errBuf
	deprecationWarned.Store(false)
	t.Cleanup(func() { stderr = origStderr; deprecationWarned.Store(false) })

	const marker = "zz-server-text"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Deprecation", "@1767225600 "+marker)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	out := captureStdout(t, func() {
		for i := 0; i < 2; i++ {
			client := &Client{httpClient: &http.Client{}, baseURL: server.URL}
			if _, err := client.DoRequest("GET", "/test", nil); err != nil {
				t.Fatal(err)
			}
		}
	})

	if out != "" {
		t.Errorf("stdout = %q, want nothing", out)
	}
	lines := strings.Split(strings.TrimRight(errBuf.String(), "\n"), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], "deprecated") {
		t.Errorf("stderr = %q, want one deprecation line", errBuf.String())
	}
	if strings.Contains(errBuf.String(), marker) {
		t.Errorf("stderr shows server text from the header: %q", errBuf.String())
	}
}

func TestNoDeprecationHeaderNoWarning(t *testing.T) {
	var errBuf bytes.Buffer
	origStderr := stderr
	stderr = &errBuf
	t.Cleanup(func() { stderr = origStderr })

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	client := &Client{httpClient: &http.Client{}, baseURL: server.URL}
	if _, err := client.DoRequest("GET", "/test", nil); err != nil {
		t.Fatal(err)
	}
	if errBuf.Len() != 0 {
		t.Errorf("stderr = %q, want nothing", errBuf.String())
	}
}

// isolateHome gives the test an empty HOME and no key from the environment.
func isolateHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ZENFRA_API_TOKEN", "")
	t.Setenv("ZENFRA_API_ENDPOINT", "")
	return home
}

func TestDoRequestErrorText(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   []string
	}{
		{"error key only", 404, `{"error":"output_not_found"}`, []string{"404", "output_not_found"}},
		{"code and message", 404, `{"code":"not_found","message":"run not found"}`, []string{"404", "run not found"}},
		{"error and message", 403, `{"error":"forbidden","message":"insufficient role"}`, []string{"403", "insufficient role"}},
		{"plain text", 502, "upstream unavailable\n", []string{"502", "upstream unavailable"}},
		{"version unsupported", 400, `{"code":"client_version_unsupported","message":"update zenfra-cli to v1.2.0 or later"}`, []string{"update zenfra-cli to v1.2.0 or later"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateHome(t)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			client := &Client{httpClient: newHTTPClient(), baseURL: server.URL}
			_, err := client.DoRequest("GET", "/test", nil)
			if err == nil {
				t.Fatal("want an error")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not contain %q", err.Error(), w)
				}
			}
		})
	}
}

// A 403 insufficient_role names the role from the WWW-Authenticate scope;
// every other 403 keeps the server message alone.
func TestDoRequest403NamesNeededRole(t *testing.T) {
	const roleBody = `{"error":"insufficient_role","message":"insufficient permissions"}`
	challenge := func(scope string) string {
		return `Bearer error="insufficient_scope", error_description="insufficient permissions", scope="` + scope + `"`
	}
	hint := "The role of an API key is set when the key is created"
	tests := []struct {
		name, header, body string
		want, notWant      []string
	}{
		{"admin", challenge("role:admin"), roleBody,
			[]string{"API error (403): insufficient permissions", "needs an API key with at least the Admin role", hint}, nil},
		{"write", challenge("role:write"), roleBody, []string{"at least the Write role", hint}, nil},
		{"read", challenge("role:read"), roleBody, []string{"at least the Read role", hint}, nil},
		{"owner-held action", challenge("role:"), roleBody,
			[]string{"API error (403): insufficient permissions"}, []string{"role.", hint}},
		{"unknown role", challenge("role:root"), roleBody, []string{"insufficient permissions"}, []string{"root", hint}},
		{"no header", "", roleBody, []string{"insufficient permissions"}, []string{hint}},
		{"other parameter ending in scope", `Bearer x-scope="role:admin", scope="role:write"`, roleBody,
			[]string{"at least the Write role"}, []string{"Admin"}},
		{"other code with a role scope", challenge("role:admin"), `{"error":"forbidden","message":"not allowed"}`,
			[]string{"API error (403): not allowed"}, []string{hint}},
		{"token type", challenge("type:user"), `{"error":"forbidden_token_type","message":"user token required"}`,
			[]string{"API error (403): user token required"}, []string{hint}},
		{"inactive user", `Bearer error="insufficient_scope"`, `{"error":"forbidden","message":"user account is inactive"}`,
			[]string{"API error (403): user account is inactive"}, []string{hint}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateHome(t)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tt.header != "" {
					w.Header().Set("WWW-Authenticate", tt.header)
				}
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			client := &Client{httpClient: newHTTPClient(), baseURL: server.URL}
			_, err := client.DoRequest("GET", "/test", nil)
			if err == nil {
				t.Fatal("want an error")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not contain %q", err.Error(), w)
				}
			}
			for _, w := range tt.notWant {
				if strings.Contains(err.Error(), w) {
					t.Errorf("error %q contains %q", err.Error(), w)
				}
			}
		})
	}
}

// Commands choose a hint by the status and the wire code, never by the text.
func TestDoRequestErrorIsTyped(t *testing.T) {
	tests := []struct {
		name, body, code, text string
		status                 int
	}{
		{"error key", `{"error":"not_found","message":"cloud integration not found"}`, "not_found",
			"API error (404): cloud integration not found", 404},
		{"code key", `{"code":"x","message":"m"}`, "x", "API error (409): m", 409},
		{"error before code", `{"error":"e","code":"c","message":"m"}`, "e", "API error (422): m", 422},
		{"plain text", "upstream unavailable\n", "", "API error (502): upstream unavailable", 502},
		{"numeric code keeps the text", `{"code":500,"message":"m"}`, "", "API error (500): m", 500},
		{"empty body", "", "", "API error (500): Internal Server Error", 500},
		{"string error, numeric code", `{"error":"not_found","code":404,"message":"m"}`, "not_found",
			"API error (404): m", 404},
		{"numeric error, string code", `{"error":404,"code":"not_found","message":"m"}`, "not_found",
			"API error (404): {\"error\":404,\"code\":\"not_found\",\"message\":\"m\"}", 404},
		{"401", `{"error":"unauthorized","message":"invalid or expired token"}`, "unauthorized",
			"API error (401): invalid or expired token. Run 'zenfra login'", 401},
		{"403", `{"error":"forbidden","message":"not allowed"}`, "forbidden", "API error (403): not allowed", 403},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateHome(t)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			client := &Client{httpClient: newHTTPClient(), baseURL: server.URL}
			_, err := client.DoRequest("GET", "/test", nil)
			var apiErr *APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("error %v (%T) is not an *APIError", err, err)
			}
			if apiErr.Status != tt.status || apiErr.Code != tt.code {
				t.Errorf("Status, Code = %d, %q; want %d, %q", apiErr.Status, apiErr.Code, tt.status, tt.code)
			}
			if err.Error() != tt.text {
				t.Errorf("text = %q, want %q", err.Error(), tt.text)
			}
		})
	}
}

// The redaction of the key keeps the type of the error.
func TestRedactedErrorStaysTyped(t *testing.T) {
	isolateHome(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not_found","message":"no zenfra_synthetic_key"}`))
	}))
	defer server.Close()

	client := &Client{httpClient: newHTTPClient(), baseURL: server.URL, token: "zenfra_synthetic_key"}
	_, err := client.DoRequest("GET", "/test", nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 404 || apiErr.Code != "not_found" {
		t.Fatalf("error %v (%T) lost its status or code", err, err)
	}
	if err.Error() != "API error (404): no [redacted]" {
		t.Errorf("text = %q", err.Error())
	}
}

// A body that cannot be read keeps the known status; the cause stays reachable.
func TestUnreadableErrorBodyKeepsStatus(t *testing.T) {
	isolateHome(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not_found"`))
	}))
	defer server.Close()

	client := &Client{httpClient: newHTTPClient(), baseURL: server.URL}
	_, err := client.DoRequest("GET", "/test", nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 404 || apiErr.Code != "" {
		t.Fatalf("error %v (%T): want an *APIError with status 404 and no code", err, err)
	}
	if err.Error() != "failed to read response: unexpected EOF" {
		t.Errorf("text = %q", err.Error())
	}
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("errors.Is(err, io.ErrUnexpectedEOF) = false for %v", err)
	}
}

// A success status with a body that cannot be read stays a plain error.
func TestUnreadableSuccessBodyIsNotAPIError(t *testing.T) {
	isolateHome(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok"`))
	}))
	defer server.Close()

	client := &Client{httpClient: newHTTPClient(), baseURL: server.URL}
	_, err := client.DoRequest("GET", "/test", nil)
	var apiErr *APIError
	if err == nil || errors.As(err, &apiErr) {
		t.Fatalf("error %v (%T): want a plain error", err, err)
	}
	if !strings.HasPrefix(err.Error(), "failed to read response: ") {
		t.Errorf("text = %q", err.Error())
	}
}

// A key in the wire code only is redacted too, though no command prints Code.
func TestRedactsKeyFromCode(t *testing.T) {
	isolateHome(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"zenfra_synthetic_key","message":"m"}`))
	}))
	defer server.Close()

	client := &Client{httpClient: newHTTPClient(), baseURL: server.URL, token: "zenfra_synthetic_key"}
	_, err := client.DoRequest("GET", "/test", nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error %v (%T) is not an *APIError", err, err)
	}
	if apiErr.Code != "[redacted]" || err.Error() != "API error (400): m" {
		t.Errorf("Code, text = %q, %q", apiErr.Code, err.Error())
	}
}

// The API answers 401 as {"error": code, "message": msg}.
func TestDoRequest401KeepsCredentials(t *testing.T) {
	home := isolateHome(t)
	if err := auth.StoreCredentials(&auth.Credentials{AccessToken: "zenfra_synthetic_key", TokenType: "Bearer"}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized","message":"invalid or expired token"}`))
	}))
	defer server.Close()

	client := &Client{httpClient: newHTTPClient(), baseURL: server.URL, token: "zenfra_synthetic_key"}
	_, err := client.DoRequest("GET", "/test", nil)
	if err == nil {
		t.Fatal("want an error")
	}
	for _, w := range []string{"invalid or expired token", "zenfra login"} {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("error %q does not contain %q", err.Error(), w)
		}
	}
	if strings.Contains(err.Error(), "zenfra_synthetic_key") {
		t.Errorf("error shows the key: %q", err.Error())
	}
	if _, statErr := os.Stat(filepath.Join(home, ".zenfra", "credentials")); statErr != nil {
		t.Errorf("credentials file is gone after 401: %v", statErr)
	}
}

func TestRedirectToOtherOriginRefused(t *testing.T) {
	isolateHome(t)
	var otherHits int
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		otherHits++
		_, _ = w.Write([]byte(`{}`))
	}))
	defer other.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/steal", http.StatusFound)
	}))
	defer origin.Close()

	client := &Client{httpClient: newHTTPClient(), baseURL: origin.URL, token: "zenfra_synthetic_key"}
	_, err := client.DoRequest("GET", "/test", nil)
	if err == nil {
		t.Fatal("want an error for a redirect to a different origin")
	}
	if otherHits != 0 {
		t.Errorf("the other origin got %d requests", otherHits)
	}
	if strings.Contains(err.Error(), "zenfra_synthetic_key") {
		t.Errorf("error shows the key: %q", err.Error())
	}
}

func TestRedirectSameOriginFollowed(t *testing.T) {
	isolateHome(t)
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			http.Redirect(w, r, server.URL+"/new", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	client := &Client{httpClient: newHTTPClient(), baseURL: server.URL}
	data, err := client.DoRequest("GET", "/old", nil)
	if err != nil {
		t.Fatalf("same-origin redirect: %v", err)
	}
	if string(data) != `{"ok":true}` {
		t.Errorf("body = %q", data)
	}
}

func TestSameOrigin(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"https://api.zenfra.cloud/x", "https://api.zenfra.cloud:443/y", true},
		{"https://API.zenfra.cloud/x", "https://api.zenfra.cloud/y", true},
		{"https://api.zenfra.cloud/x", "http://api.zenfra.cloud/y", false},
		{"https://api.zenfra.cloud/x", "https://api.zenfra.cloud:8443/y", false},
		{"https://api.zenfra.cloud/x", "https://other.example/y", false},
		{"http://[fe80::1%25en0]:8080/x", "http://[fe80::1%25en0]:8080/y", true},
		{"http://[fe80::1%25en0]:8080/x", "http://[fe80::1%25EN0]:8080/y", false},
		{"http://[FE80::1%25en0]:8080/x", "http://[fe80::1%25en0]:8080/y", true},
	}
	for _, tt := range tests {
		a, _ := url.Parse(tt.a)
		b, _ := url.Parse(tt.b)
		if got := sameOrigin(a, b); got != tt.want {
			t.Errorf("sameOrigin(%s, %s) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

// A server can echo the key in an error body; the CLI must not print it.
func TestErrorTextRedactsKeyFromBody(t *testing.T) {
	isolateHome(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"bad key zenfra_synthetic_key"}`))
	}))
	defer server.Close()

	client := &Client{httpClient: newHTTPClient(), baseURL: server.URL, token: "zenfra_synthetic_key"}
	_, err := client.DoRequest("GET", "/test", nil)
	if err == nil {
		t.Fatal("want an error")
	}
	if strings.Contains(err.Error(), "zenfra_synthetic_key") {
		t.Errorf("error shows the key: %q", err.Error())
	}
	if !strings.Contains(err.Error(), "bad key") {
		t.Errorf("error lost the server message: %q", err.Error())
	}
}

// Go puts a refused redirect target into url.Error; a server can put the key there.
func TestErrorTextRedactsKeyFromLocation(t *testing.T) {
	isolateHome(t)
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer other.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/?k=zenfra_synthetic_key", http.StatusTemporaryRedirect)
	}))
	defer origin.Close()

	client := &Client{httpClient: newHTTPClient(), baseURL: origin.URL, token: "zenfra_synthetic_key"}
	_, err := client.DoRequest("POST", "/test", map[string]string{"a": "b"})
	if err == nil {
		t.Fatal("want an error")
	}
	if strings.Contains(err.Error(), "zenfra_synthetic_key") {
		t.Errorf("error shows the key: %q", err.Error())
	}
}

// authServer records the Authorization header of each request.
func authServer(t *testing.T, got *[]string, body string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*got = append(*got, r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server
}

func TestNewSendsEnvKeyOverStoredKey(t *testing.T) {
	isolateHome(t)
	if err := auth.StoreCredentials(&auth.Credentials{AccessToken: "zenfra_stored_key", TokenType: "Bearer"}); err != nil {
		t.Fatal(err)
	}
	var got []string
	server := authServer(t, &got, `{}`)
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_env_key")
	t.Setenv("ZENFRA_API_ENDPOINT", server.URL)
	config.InitDefaults()

	if _, err := New().DoRequest("GET", "/test", nil); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "Bearer zenfra_env_key" {
		t.Errorf("Authorization = %q, want the env key", got)
	}
}

func TestNewWithTokenSendsGivenKey(t *testing.T) {
	isolateHome(t)
	if err := auth.StoreCredentials(&auth.Credentials{AccessToken: "zenfra_stored_key", TokenType: "Bearer"}); err != nil {
		t.Fatal(err)
	}
	var got []string
	server := authServer(t, &got, `{}`)
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_env_key")
	t.Setenv("ZENFRA_API_ENDPOINT", server.URL)
	config.InitDefaults()

	if _, err := NewWithToken("zenfra_candidate_key").DoRequest("GET", "/test", nil); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "Bearer zenfra_candidate_key" {
		t.Errorf("Authorization = %q, want the candidate key", got)
	}
}

func TestNewWithoutKeySendsNoRequest(t *testing.T) {
	isolateHome(t)
	var got []string
	server := authServer(t, &got, `{}`)
	t.Setenv("ZENFRA_API_ENDPOINT", server.URL)
	config.InitDefaults()

	_, err := New().DoRequest("GET", "/test", nil)
	if err == nil || !strings.Contains(err.Error(), "zenfra login") {
		t.Errorf("err = %v, want a login hint", err)
	}
	if len(got) != 0 {
		t.Errorf("server got %d requests without a key", len(got))
	}
}

func readFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The fixture is a GET /users/me answer.
func TestGetMe(t *testing.T) {
	var method, path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		_, _ = w.Write([]byte(readFixture(t, "users_me.json")))
	}))
	defer server.Close()

	user, err := NewWithToken("zenfra_synthetic_key").withBaseURL(server.URL).GetMe()
	if err != nil {
		t.Fatal(err)
	}
	if method != "GET" || path != "/api/v1/users/me" {
		t.Errorf("request = %s %s, want GET /api/v1/users/me", method, path)
	}
	if user.ID != "65f0c0ffee0000000000a001" || user.Email != "dev@example.test" || user.Name != "Dev User" ||
		user.Role != "admin" || user.OrganizationID != "65f0c0ffee0000000000b001" {
		t.Errorf("user = %+v", user)
	}
	if user.Organization == nil || user.Organization.Name != "Example Org" {
		t.Errorf("organization = %+v, want Example Org", user.Organization)
	}
}

// The organization object is best effort; organization_id is always there.
func TestGetMeWithoutOrganization(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"65f0c0ffee0000000000a001","email":"dev@example.test","name":"Dev User","organization_id":"65f0c0ffee0000000000b001","role":"member","email_verified":false}`))
	}))
	defer server.Close()

	user, err := NewWithToken("zenfra_synthetic_key").withBaseURL(server.URL).GetMe()
	if err != nil {
		t.Fatal(err)
	}
	if user.Organization != nil || user.OrganizationID != "65f0c0ffee0000000000b001" {
		t.Errorf("user = %+v, want organization_id only", user)
	}
}

func TestGetMe401(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthenticated","message":"invalid token"}`))
	}))
	defer server.Close()

	_, err := NewWithToken("zenfra_synthetic_key").withBaseURL(server.URL).GetMe()
	if err == nil || !strings.Contains(err.Error(), "invalid token") || !strings.Contains(err.Error(), "zenfra login") {
		t.Errorf("err = %v, want the server message and the login hint", err)
	}
}

// withBaseURL points a client at a test server (test-only helper).
func (c *Client) withBaseURL(u string) *Client {
	c.baseURL = u
	return c
}

// A stored key goes only to the origin it was checked with (credentials "endpoint").
func TestNewStoredKeyOtherOriginSendsNoRequest(t *testing.T) {
	isolateHome(t)
	if err := auth.StoreCredentials(&auth.Credentials{AccessToken: "zenfra_stored_key", TokenType: "Bearer", Endpoint: "https://api.zenfra.cloud:443"}); err != nil {
		t.Fatal(err)
	}
	var got []string
	server := authServer(t, &got, `{}`)
	t.Setenv("ZENFRA_API_ENDPOINT", server.URL)
	config.InitDefaults()

	_, err := New().DoRequest("GET", "/test", nil)
	if err == nil || !strings.Contains(err.Error(), "zenfra login") {
		t.Errorf("err = %v, want a login hint", err)
	}
	if len(got) != 0 {
		t.Errorf("server got %d requests", len(got))
	}
}

func TestNewStoredKeySameOriginSent(t *testing.T) {
	isolateHome(t)
	var got []string
	server := authServer(t, &got, `{}`)
	u, _ := url.Parse(server.URL)
	if err := auth.StoreCredentials(&auth.Credentials{AccessToken: "zenfra_stored_key", TokenType: "Bearer", Endpoint: auth.Origin(u)}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ZENFRA_API_ENDPOINT", server.URL)
	config.InitDefaults()

	if _, err := New().DoRequest("GET", "/test", nil); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "Bearer zenfra_stored_key" {
		t.Errorf("Authorization = %q, want the stored key", got)
	}
}

// roundTripFunc records requests without any network access.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func recordingClient(baseURL string, sent *[]string) *Client {
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		*sent = append(*sent, r.URL.String())
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{}`)), Header: http.Header{}, Request: r}, nil
	})
	return &Client{httpClient: &http.Client{Transport: transport}, baseURL: baseURL, token: "zenfra_synthetic_key"}
}

// The key never goes over plain HTTP to a host that is not loopback: every key source
// (login candidate, env, stored file) goes through DoRequest.
func TestKeyNotSentOverPlainHTTPToRemoteHost(t *testing.T) {
	for _, base := range []string{"http://api.zenfra.example", "http://10.0.0.5:8080", "HTTP://api.zenfra.example"} {
		var sent []string
		_, err := recordingClient(base, &sent).DoRequest("GET", "/api/v1/users/me", nil)
		if err == nil {
			t.Errorf("%s: want an error", base)
		}
		if len(sent) != 0 {
			t.Errorf("%s: sent %v", base, sent)
		}
		if err != nil && strings.Contains(err.Error(), "zenfra_synthetic_key") {
			t.Errorf("error shows the key: %v", err)
		}
	}
}

func TestKeySentOverHTTPSAndLoopbackHTTP(t *testing.T) {
	for _, base := range []string{"https://api.zenfra.example", "http://127.0.0.1:8080", "http://[::1]:8080", "http://localhost:8080"} {
		var sent []string
		if _, err := recordingClient(base, &sent).DoRequest("GET", "/api/v1/users/me", nil); err != nil {
			t.Errorf("%s: %v", base, err)
		}
		if len(sent) != 1 {
			t.Errorf("%s: sent %d requests, want 1", base, len(sent))
		}
	}
}

// -o json/yaml print the decoded type, so it must keep the whole organization
// object.
func TestOrganizationKeepsFullShape(t *testing.T) {
	fixture := readFixture(t, "organization_current.json")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fixture))
	}))
	defer server.Close()

	org, err := NewWithToken("zenfra_synthetic_key").withBaseURL(server.URL).GetOrganizationDetails()
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(org)
	if err != nil {
		t.Fatal(err)
	}
	var want, got map[string]any
	_ = json.Unmarshal([]byte(fixture), &want)
	_ = json.Unmarshal(out, &got)
	if !reflect.DeepEqual(want, got) {
		t.Errorf("re-encoded organization differs from the API response:\nwant %v\ngot  %v", want, got)
	}
}

// sameJSON fails the test when got does not encode to the same JSON object as want.
func sameJSON(t *testing.T, name, want string, got any) {
	t.Helper()
	out, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var w, g any
	_ = json.Unmarshal([]byte(want), &w)
	_ = json.Unmarshal(out, &g)
	if !reflect.DeepEqual(w, g) {
		t.Errorf("%s: re-encoded value differs from the API response:\nwant %s\ngot  %s", name, want, out)
	}
}

// fixtureServer answers every request with one fixture and records method and path.
func fixtureServer(t *testing.T, fixture string, method, path *string) *Client {
	t.Helper()
	body := readFixture(t, fixture)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*method, *path = r.Method, r.URL.Path
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return NewWithToken("zenfra_synthetic_key").withBaseURL(server.URL)
}

// The fixtures are GET answers for one space, stack, bundle, run and worker
// pool.
func TestGetDetails(t *testing.T) {
	t.Run("space", func(t *testing.T) {
		var method, path string
		got, err := fixtureServer(t, "space.json", &method, &path).GetSpaceDetails("65f0c0ffee0000000000c001")
		if err != nil {
			t.Fatal(err)
		}
		if method != "GET" || path != "/api/v1/spaces/65f0c0ffee0000000000c001" {
			t.Errorf("request = %s %s", method, path)
		}
		if got.ID != "65f0c0ffee0000000000c001" || got.Name != "Production" || got.Slug != "production" ||
			got.ParentID != "65f0c0ffee0000000000c000" || got.StackCount != 3 || got.CreatedAt.Day() != 1 {
			t.Errorf("space = %+v", got)
		}
		sameJSON(t, "space", readFixture(t, "space.json"), got)
	})
	t.Run("stack", func(t *testing.T) {
		var method, path string
		got, err := fixtureServer(t, "stack.json", &method, &path).GetStackDetails("65f0c0ffee0000000000d001")
		if err != nil {
			t.Fatal(err)
		}
		if method != "GET" || path != "/api/v1/stacks/65f0c0ffee0000000000d001" {
			t.Errorf("request = %s %s", method, path)
		}
		if got.ID != "65f0c0ffee0000000000d001" || got.SpaceID != "65f0c0ffee0000000000c001" || got.Slug != "network" ||
			got.WorkerPoolID != "65f0c0ffee0000000000e001" || got.WorkerPoolName != "private-eu" ||
			got.IAC.Engine != "opentofu" || got.IAC.Version != "1.8.0" || got.Source.Type != "raw_git" ||
			got.Source.RawGit == nil || got.Source.RawGit.URL != "https://git.example.test/infra.git" ||
			got.Source.RawGit.Ref.Name != "main" || got.Source.RawGit.Path != "network" {
			t.Errorf("stack = %+v", got)
		}
		sameJSON(t, "stack", readFixture(t, "stack.json"), got)
	})
	t.Run("bundle", func(t *testing.T) {
		var method, path string
		got, err := fixtureServer(t, "bundle.json", &method, &path).GetBundleDetails("65f0c0ffee0000000000aa01")
		if err != nil {
			t.Fatal(err)
		}
		if method != "GET" || path != "/api/v1/bundles/65f0c0ffee0000000000aa01" {
			t.Errorf("request = %s %s", method, path)
		}
		if got.ID != "65f0c0ffee0000000000aa01" || got.Slug != "aws-credentials" || got.SpaceID != "65f0c0ffee0000000000c001" ||
			got.Description != "Shared AWS settings" || got.AttachedStacksCount != 5 || len(got.Labels) != 1 {
			t.Errorf("bundle = %+v", got)
		}
		sameJSON(t, "bundle", readFixture(t, "bundle.json"), got)
	})
	t.Run("run", func(t *testing.T) {
		var method, path string
		got, err := fixtureServer(t, "run.json", &method, &path).GetRunDetails("65f0c0ffee0000000000f001")
		if err != nil {
			t.Fatal(err)
		}
		if method != "GET" || path != "/api/v1/runs/65f0c0ffee0000000000f001" {
			t.Errorf("request = %s %s", method, path)
		}
		if got.ID != "65f0c0ffee0000000000f001" || got.Type != "TRACKED" || got.Status != "AWAITING_APPROVAL" ||
			got.StackID != "65f0c0ffee0000000000d001" || got.TriggeredAt.Hour() != 12 || got.GitRef != "main" {
			t.Errorf("run = %+v", got)
		}
		sameJSON(t, "run", readFixture(t, "run.json"), got)
	})
	t.Run("worker pool", func(t *testing.T) {
		var method, path string
		got, err := fixtureServer(t, "worker_pool.json", &method, &path).GetWorkerPoolDetails("65f0c0ffee0000000000e001")
		if err != nil {
			t.Fatal(err)
		}
		if method != "GET" || path != "/api/v1/worker-pools/65f0c0ffee0000000000e001" {
			t.Errorf("request = %s %s", method, path)
		}
		if got.ID != "65f0c0ffee0000000000e001" || got.Name != "private-eu" || got.PoolType != "PRIVATE" ||
			!got.Active || got.ActiveWorkersCount != 2 {
			t.Errorf("worker pool = %+v", got)
		}
		sameJSON(t, "worker pool", readFixture(t, "worker_pool.json"), got)
	})
	t.Run("user", func(t *testing.T) {
		var method, path string
		got, err := fixtureServer(t, "users_me.json", &method, &path).GetMe()
		if err != nil {
			t.Fatal(err)
		}
		sameJSON(t, "user", readFixture(t, "users_me.json"), got)
	})
}

// listCall runs one list method and returns the result, its length and the error.
type listCall struct {
	name string
	call func(*Client) (any, int, error)
}

var listCalls = []listCall{
	{"spaces", func(c *Client) (any, int, error) { v, err := c.ListSpaces(); return v, len(v), err }},
	{"stacks", func(c *Client) (any, int, error) { v, err := c.ListStacks(""); return v, len(v), err }},
	{"runs", func(c *Client) (any, int, error) { v, err := c.ListRuns(""); return v, len(v), err }},
	{"bundles", func(c *Client) (any, int, error) { v, err := c.ListBundles(); return v, len(v), err }},
	{"pools", func(c *Client) (any, int, error) { v, err := c.ListWorkerPools(); return v, len(v), err }},
	{"stack bundles", func(c *Client) (any, int, error) { v, err := c.ListStackBundles("s1"); return v, len(v), err }},
	{"vcs repositories", func(c *Client) (any, int, error) { v, err := c.ListVCSRepositories("i1"); return v, len(v), err }},
	{"cloud integrations", func(c *Client) (any, int, error) { v, err := c.ListCloudIntegrations(""); return v, len(v), err }},
	{"cloud attachments", func(c *Client) (any, int, error) { v, err := c.ListCloudAttachments("i1"); return v, len(v), err }},
}

// bodyServer answers every request with body and records the last request URL.
func bodyServer(t *testing.T, body string, got *url.URL) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got != nil {
			*got = *r.URL
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return NewWithToken("zenfra_synthetic_key").withBaseURL(server.URL)
}

// fixtureItem returns item i of the array under key in a list fixture.
func fixtureItem(t *testing.T, fixture, key string, i int) string {
	t.Helper()
	var wrapper map[string]json.RawMessage
	var items []json.RawMessage
	if err := json.Unmarshal([]byte(readFixture(t, fixture)), &wrapper); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(wrapper[key], &items); err != nil {
		t.Fatal(err)
	}
	return string(items[i])
}

// The fixtures are the list answers for spaces, stacks, runs, bundles, worker
// pools and the bundles of a stack.
func TestListEndpoints(t *testing.T) {
	t.Run("spaces", func(t *testing.T) {
		var u url.URL
		got, err := bodyServer(t, readFixture(t, "spaces_list.json"), &u).ListSpaces()
		if err != nil {
			t.Fatal(err)
		}
		if u.Path != "/api/v1/spaces" || len(got) != 2 || got[1].Slug != "staging" {
			t.Errorf("path %s, spaces %+v", u.Path, got)
		}
		sameJSON(t, "space item", fixtureItem(t, "spaces_list.json", "spaces", 0), got[0])
	})
	t.Run("stacks with space_id", func(t *testing.T) {
		var u url.URL
		got, err := bodyServer(t, readFixture(t, "stacks_list.json"), &u).ListStacks("65f0c0ffee0000000000c001")
		if err != nil {
			t.Fatal(err)
		}
		if u.Path != "/api/v1/stacks" || u.Query().Get("space_id") != "65f0c0ffee0000000000c001" {
			t.Errorf("request %s", u.String())
		}
		if len(got) != 2 || got[0].IAC.Engine != "opentofu" || got[1].WorkerPoolID != "" {
			t.Errorf("stacks %+v", got)
		}
		sameJSON(t, "stack item", fixtureItem(t, "stacks_list.json", "stacks", 1), got[1])
	})
	t.Run("runs with stack_id", func(t *testing.T) {
		var u url.URL
		got, err := bodyServer(t, readFixture(t, "runs_list.json"), &u).ListRuns("65f0c0ffee0000000000d001")
		if err != nil {
			t.Fatal(err)
		}
		if u.Path != "/api/v1/runs" || u.Query().Get("stack_id") != "65f0c0ffee0000000000d001" {
			t.Errorf("request %s", u.String())
		}
		if len(got) != 1 || got[0].Status != "AWAITING_APPROVAL" {
			t.Errorf("runs %+v", got)
		}
		sameJSON(t, "run item", fixtureItem(t, "runs_list.json", "runs", 0), got[0])
	})
	t.Run("bundles", func(t *testing.T) {
		var u url.URL
		got, err := bodyServer(t, readFixture(t, "bundles_list.json"), &u).ListBundles()
		if err != nil {
			t.Fatal(err)
		}
		if u.Path != "/api/v1/bundles" || len(got) != 1 || got[0].Slug != "aws-credentials" {
			t.Errorf("path %s, bundles %+v", u.Path, got)
		}
	})
	t.Run("worker pools", func(t *testing.T) {
		var u url.URL
		got, err := bodyServer(t, readFixture(t, "worker_pools_list.json"), &u).ListWorkerPools()
		if err != nil {
			t.Fatal(err)
		}
		if u.Path != "/api/v1/worker-pools" || len(got) != 1 || got[0].PoolType != "PRIVATE" {
			t.Errorf("path %s, pools %+v", u.Path, got)
		}
	})
	t.Run("stack bundles", func(t *testing.T) {
		var u url.URL
		got, err := bodyServer(t, readFixture(t, "stack_bundles_list.json"), &u).ListStackBundles("65f0c0ffee0000000000d001")
		if err != nil {
			t.Fatal(err)
		}
		if u.Path != "/api/v1/stacks/65f0c0ffee0000000000d001/bundles" {
			t.Errorf("path %s", u.Path)
		}
		if len(got) != 3 {
			t.Fatalf("got %d rows, want 2 explicit and 1 auto", len(got))
		}
		if got[0].Source != "explicit" || got[0].Priority == nil || *got[0].Priority != 0 || got[0].ID == "" {
			t.Errorf("row 0 = %+v, want explicit with priority 0", got[0])
		}
		if got[2].Source != "auto" || got[2].Priority != nil || got[2].ID != "" || got[2].BundleSlug != "team-defaults" {
			t.Errorf("row 2 = %+v, want auto without id and priority", got[2])
		}
		sameJSON(t, "auto row", fixtureItem(t, "stack_bundles_list.json", "auto_attached", 0), got[2])
	})
	t.Run("vcs repositories", func(t *testing.T) {
		var u url.URL
		got, err := bodyServer(t, readFixture(t, "vcs_repositories_list.json"), &u).ListVCSRepositories("65f0c0ffee0000000000a101")
		if err != nil {
			t.Fatal(err)
		}
		if u.Path != "/api/v1/vcs/integrations/65f0c0ffee0000000000a101/repos" || u.RawQuery != "" {
			t.Errorf("path %s query %q", u.Path, u.RawQuery)
		}
		if len(got) != 2 || got[0].ID != "65f0c0ffee0000000000a201" || got[0].Provider != "gitlab" || !got[0].Enabled ||
			got[0].ProviderRepo.FullName != "platform/network" || got[0].ProviderRepo.DefaultBranch != "main" || got[1].Enabled {
			t.Errorf("repositories %+v", got)
		}
		sameJSON(t, "repository", fixtureItem(t, "vcs_repositories_list.json", "repositories", 0), got[0])
	})
}

// A list response without its expected key is an error, never an empty list.
func TestListWithoutKeyIsError(t *testing.T) {
	for _, lc := range listCalls {
		if _, _, err := lc.call(bodyServer(t, `{"pagination":{"total":0},"total":0}`, nil)); err == nil {
			t.Errorf("%s: want an error for a response without the list key", lc.name)
		}
	}
	for _, body := range []string{`{"attachments":[]}`, `{"auto_attached":[]}`} {
		if _, err := bodyServer(t, body, nil).ListStackBundles("s1"); err == nil {
			t.Errorf("stack bundles %s: want an error", body)
		}
	}
}

func TestListEmptyArrayIsEmptyList(t *testing.T) {
	bodies := map[string]string{
		"spaces": `{"spaces":[]}`, "stacks": `{"stacks":null}`, "runs": `{"runs":[]}`,
		"bundles": `{"bundles":[]}`, "pools": `{"pools":[]}`, "stack bundles": `{"attachments":[],"auto_attached":null}`,
		"vcs repositories": `{"repositories":[]}`, "cloud integrations": `{"integrations":[]}`,
		"cloud attachments": `{"attachments":null}`,
	}
	for _, lc := range listCalls {
		got, n, err := lc.call(bodyServer(t, bodies[lc.name], nil))
		if err != nil || n != 0 {
			t.Errorf("%s: n=%d err=%v, want an empty list", lc.name, n, err)
			continue
		}
		if out, _ := json.Marshal(got); string(out) != "[]" {
			t.Errorf("%s: -o json prints %s, want []", lc.name, out)
		}
	}
}

func TestListFilterIsEscaped(t *testing.T) {
	var u url.URL
	if _, err := bodyServer(t, `{"runs":[]}`, &u).ListRuns("x&page=9"); err != nil {
		t.Fatal(err)
	}
	if u.Query().Get("stack_id") != "x&page=9" || u.Query().Get("page") != "" {
		t.Errorf("query = %q, want one escaped stack_id", u.RawQuery)
	}
}

// The fixtures are the answers of GET /cloud/integrations and GET
// /cloud/integrations/{id}/attachments.
func TestCloudIntegrationLists(t *testing.T) {
	t.Run("integrations with space_id", func(t *testing.T) {
		var r recorded
		got, err := recordServer(t, "cloud_integrations_list.json", &r).ListCloudIntegrations("65f0c0ffee0000000000c001")
		if err != nil {
			t.Fatal(err)
		}
		if r.method != "GET" || r.path != "/api/v1/cloud/integrations" || r.query != "space_id=65f0c0ffee0000000000c001" || len(r.body) != 0 {
			t.Errorf("request = %s %s?%s body %q", r.method, r.path, r.query, r.body)
		}
		if len(got) != 2 || got[0].ID != "65f0c0ffee0000000000ca01" || got[0].Name != "aws-production" ||
			got[0].SpaceID != "65f0c0ffee0000000000c001" || got[0].Status != "active" || got[0].Provider != "aws" ||
			got[0].AWS == nil || got[0].AWS.RoleARN != "arn:aws:iam::123456789012:role/example" || got[1].Status != "disabled" {
			t.Errorf("integrations %+v", got)
		}
		sameJSON(t, "active integration", fixtureItem(t, "cloud_integrations_list.json", "integrations", 0), got[0])
		sameJSON(t, "disabled integration", fixtureItem(t, "cloud_integrations_list.json", "integrations", 1), got[1])
	})
	t.Run("integrations without space_id", func(t *testing.T) {
		var r recorded
		if _, err := recordServer(t, "cloud_integrations_list.json", &r).ListCloudIntegrations(""); err != nil {
			t.Fatal(err)
		}
		if r.method != "GET" || r.path != "/api/v1/cloud/integrations" || r.query != "" || len(r.body) != 0 {
			t.Errorf("request = %s %s?%s body %q, want a GET with no query", r.method, r.path, r.query, r.body)
		}
	})
	t.Run("space_id is escaped", func(t *testing.T) {
		var r recorded
		if _, err := recordServer(t, "cloud_integrations_list.json", &r).ListCloudIntegrations("x&page=9"); err != nil {
			t.Fatal(err)
		}
		q, _ := url.ParseQuery(r.query)
		if q.Get("space_id") != "x&page=9" || q.Get("page") != "" {
			t.Errorf("query = %q, want one escaped space_id", r.query)
		}
	})
	t.Run("attachments", func(t *testing.T) {
		var r recorded
		got, err := recordServer(t, "cloud_attachments_list.json", &r).ListCloudAttachments("65f0c0ffee0000000000ca01")
		if err != nil {
			t.Fatal(err)
		}
		if r.method != "GET" || r.path != "/api/v1/cloud/integrations/65f0c0ffee0000000000ca01/attachments" ||
			r.query != "" || len(r.body) != 0 {
			t.Errorf("request = %s %s?%s body %q", r.method, r.path, r.query, r.body)
		}
		if len(got) != 3 {
			t.Fatalf("attachments %+v", got)
		}
		pair := func(a types.CloudAttachment) string {
			if a.Read == nil || a.Write == nil {
				return "absent"
			}
			return fmt.Sprintf("%t/%t", *a.Read, *a.Write)
		}
		for i, want := range []string{"true/true", "true/false", "false/true"} {
			if pair(got[i]) != want {
				t.Errorf("attachment %d read/write = %s, want %s", i, pair(got[i]), want)
			}
			sameJSON(t, "attachment", fixtureItem(t, "cloud_attachments_list.json", "attachments", i), got[i])
		}
		if got[0].ID != "65f0c0ffee0000000000cb01" || got[0].IntegrationID != "65f0c0ffee0000000000ca01" ||
			got[0].StackID != "65f0c0ffee0000000000d001" || got[0].Permission != "write" ||
			!strings.HasSuffix(got[0].ExternalIDs["read"], "@network@read") ||
			!strings.HasSuffix(got[0].ExternalIDs["write"], "@network@write") {
			t.Errorf("attachment 0 = %+v", got[0])
		}
		if _, ok := got[2].ExternalIDs["read"]; ok || got[2].ExternalIDs["write"] == "" {
			t.Errorf("write-only external IDs = %v", got[2].ExternalIDs)
		}
	})
	t.Run("read and write absent", func(t *testing.T) {
		got, err := bodyServer(t, `{"attachments":[{"id":"a1","stack_id":"s1"}]}`, nil).ListCloudAttachments("i1")
		if err != nil {
			t.Fatal(err)
		}
		if got[0].Read != nil || got[0].Write != nil {
			t.Errorf("Read, Write = %v, %v; want nil, nil", got[0].Read, got[0].Write)
		}
	})
}

// The CLI always sends both booleans: the API's default (neither set means
// both) never decides.
func TestAttachCloudIntegration(t *testing.T) {
	for _, tt := range []struct {
		name        string
		read, write bool
		body        string
	}{
		{"read", true, false, `{"stack_id":"65f0c0ffee0000000000d001","read":true,"write":false}`},
		{"write", true, true, `{"stack_id":"65f0c0ffee0000000000d001","read":true,"write":true}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got recorded
			att, err := recordServerStatus(t, http.StatusCreated, "cloud_attachment.json", &got).AttachCloudIntegration("65f0c0ffee0000000000ca01",
				&types.AttachCloudIntegrationRequest{StackID: "65f0c0ffee0000000000d001", Read: tt.read, Write: tt.write})
			if err != nil {
				t.Fatal(err)
			}
			if got.method != "POST" || got.path != "/api/v1/cloud/integrations/65f0c0ffee0000000000ca01/attachments" {
				t.Errorf("request = %s %s", got.method, got.path)
			}
			if string(got.body) != tt.body {
				t.Errorf("body = %s, want %s", got.body, tt.body)
			}
			if att.ID != "65f0c0ffee0000000000cb01" {
				t.Errorf("attachment = %+v", att)
			}
			sameJSON(t, "attach answer", readFixture(t, "cloud_attachment.json"), att)
		})
	}
}

func TestDetachCloudIntegration(t *testing.T) {
	var got recorded
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = recorded{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, body: b}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	err := NewWithToken("zenfra_synthetic_key").withBaseURL(server.URL).
		DetachCloudIntegration("65f0c0ffee0000000000ca01", "65f0c0ffee0000000000cb01")
	if err != nil {
		t.Fatal(err)
	}
	if got.method != "DELETE" || got.path != "/api/v1/cloud/integrations/65f0c0ffee0000000000ca01/attachments/65f0c0ffee0000000000cb01" ||
		len(got.body) != 0 {
		t.Errorf("request = %s %s body %q", got.method, got.path, got.body)
	}
}

// A write is confirmed only by the status its handler gives: 201 for the
// attach, 204 for the detach. Another status below 400, or a redirect to a
// page of the same origin, is an error, not a success.
func TestCloudIntegrationWritesNeedTheirStatus(t *testing.T) {
	req := &types.AttachCloudIntegrationRequest{StackID: "65f0c0ffee0000000000d001", Read: true}
	for _, status := range []int{http.StatusOK, http.StatusAccepted, http.StatusFound} {
		var got recorded
		_, err := recordServerStatus(t, status, "cloud_attachment.json", &got).AttachCloudIntegration("65f0c0ffee0000000000ca01", req)
		want := fmt.Sprintf("unexpected answer: HTTP status %d, not 201", status)
		if err == nil || err.Error() != want {
			t.Errorf("attach %d: err = %v, want %q", status, err, want)
		}
	}
	for _, status := range []int{http.StatusOK, http.StatusAccepted} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
		err := NewWithToken("zenfra_synthetic_key").withBaseURL(server.URL).
			DetachCloudIntegration("65f0c0ffee0000000000ca01", "65f0c0ffee0000000000cb01")
		server.Close()
		want := fmt.Sprintf("unexpected answer: HTTP status %d, not 204", status)
		if err == nil || err.Error() != want {
			t.Errorf("detach %d: err = %v, want %q", status, err, want)
		}
	}
}

// A redirect is the answer of a write, never followed: the status that
// confirms a write must come from the write itself. The redirect targets
// answer what would pass the status check.
func TestCloudIntegrationWritesDoNotFollowRedirects(t *testing.T) {
	for _, tt := range []struct {
		name, target, want   string
		status, targetStatus int
		call                 func(*Client) error
	}{
		{"detach to a login page", "/login", "unexpected answer: HTTP status 302, not 204", http.StatusFound, http.StatusOK,
			func(c *Client) error {
				return c.DetachCloudIntegration("65f0c0ffee0000000000ca01", "65f0c0ffee0000000000cb01")
			}},
		{"detach to a 204", "/other", "unexpected answer: HTTP status 302, not 204", http.StatusFound, http.StatusNoContent,
			func(c *Client) error {
				return c.DetachCloudIntegration("65f0c0ffee0000000000ca01", "65f0c0ffee0000000000cb01")
			}},
		{"attach to a 201", "/other", "unexpected answer: HTTP status 307, not 201", http.StatusTemporaryRedirect, http.StatusCreated,
			func(c *Client) error {
				_, err := c.AttachCloudIntegration("65f0c0ffee0000000000ca01",
					&types.AttachCloudIntegrationRequest{StackID: "65f0c0ffee0000000000d001", Read: true, Write: true})
				return err
			}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var targetHits int
			var server *httptest.Server
			server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == tt.target {
					targetHits++
					w.WriteHeader(tt.targetStatus)
					_, _ = w.Write([]byte(readFixture(t, "cloud_attachment.json")))
					return
				}
				http.Redirect(w, r, server.URL+tt.target, tt.status)
			}))
			defer server.Close()
			err := tt.call(NewWithToken("zenfra_synthetic_key").withBaseURL(server.URL))
			if err == nil || err.Error() != tt.want {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
			if targetHits != 0 {
				t.Errorf("the redirect target got %d requests, want 0", targetHits)
			}
		})
	}
}

// A create that is followed by an attach needs its own 201: a redirect or a
// 202 does not say which stack the grant would go to.
func TestCreateStackConfirmed(t *testing.T) {
	req := &types.CreateStackRequest{SpaceID: "65f0c0ffee0000000000c001", Name: "network"}
	var got recorded
	stack, err := recordServerStatus(t, http.StatusCreated, "stack.json", &got).CreateStackConfirmed(req)
	if err != nil || stack.ID != "65f0c0ffee0000000000d001" || got.method != "POST" || got.path != "/api/v1/stacks" {
		t.Errorf("201: stack %+v, err %v, request %s %s", stack, err, got.method, got.path)
	}
	for _, status := range []int{http.StatusOK, http.StatusAccepted} {
		_, err := recordServerStatus(t, status, "stack.json", &got).CreateStackConfirmed(req)
		if want := fmt.Sprintf("unexpected answer: HTTP status %d, not 201", status); err == nil || err.Error() != want {
			t.Errorf("%d: err = %v, want %q", status, err, want)
		}
	}
	var targetHits int
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/stacks/existing" {
			targetHits++
			_, _ = w.Write([]byte(readFixture(t, "stack.json")))
			return
		}
		http.Redirect(w, r, server.URL+"/api/v1/stacks/existing", http.StatusFound)
	}))
	defer server.Close()
	_, err = NewWithToken("zenfra_synthetic_key").withBaseURL(server.URL).CreateStackConfirmed(req)
	if err == nil || err.Error() != "unexpected answer: HTTP status 302, not 201" || targetHits != 0 {
		t.Errorf("redirect: err = %v, target hits %d", err, targetHits)
	}
}

// Other calls still follow a same-origin redirect.
func TestReadsStillFollowRedirects(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/new" {
			_, _ = w.Write([]byte(`{"attachments":[]}`))
			return
		}
		http.Redirect(w, r, server.URL+"/new", http.StatusFound)
	}))
	defer server.Close()
	if _, err := NewWithToken("zenfra_synthetic_key").withBaseURL(server.URL).ListCloudAttachments("i1"); err != nil {
		t.Errorf("list after a redirect: %v", err)
	}
}

// An ID with URL syntax would change the request target, so it is refused
// before any request.
func TestCloudIntegrationPathIDRefused(t *testing.T) {
	var hits int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++ }))
	defer server.Close()
	c := NewWithToken("zenfra_synthetic_key").withBaseURL(server.URL)
	const good = "65f0c0ffee0000000000ca01"
	req := &types.AttachCloudIntegrationRequest{StackID: "65f0c0ffee0000000000d001", Read: true}
	for _, bad := range []string{"", ".", "..", "i1/attachments?", "i1?x=1", "i1#x", "i1%2Fx", `i1\x`, "../stacks"} {
		calls := map[string]error{
			"list-attachments":       func() error { _, err := c.ListCloudAttachments(bad); return err }(),
			"attach":                 func() error { _, err := c.AttachCloudIntegration(bad, req); return err }(),
			"detach, integration ID": c.DetachCloudIntegration(bad, good),
			"detach, attachment ID":  c.DetachCloudIntegration(good, bad),
		}
		for name, err := range calls {
			if err == nil || !strings.Contains(err.Error(), "invalid ID") {
				t.Errorf("%s with %q: err = %v, want an invalid ID error", name, bad, err)
			}
			// An attachment ID comes from the server: the error never repeats it.
			if len(bad) > 2 && err != nil && strings.Contains(err.Error(), bad) {
				t.Errorf("%s: the error repeats the ID %q: %v", name, bad, err)
			}
		}
	}
	if hits != 0 {
		t.Errorf("%d requests sent, want none", hits)
	}
}

// recorded is one request a recordServer saw.
type recorded struct {
	method, path, query string
	body                []byte
}

// recordServer answers every request with fixture and records the last request.
func recordServer(t *testing.T, fixture string, got *recorded) *Client {
	t.Helper()
	return recordServerStatus(t, http.StatusOK, fixture, got)
}

// recordServerStatus is recordServer with another status than 200.
func recordServerStatus(t *testing.T, status int, fixture string, got *recorded) *Client {
	t.Helper()
	body := readFixture(t, fixture)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*got = recorded{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, body: b}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return NewWithToken("zenfra_synthetic_key").withBaseURL(server.URL)
}

// The fixtures are the answers of POST /runs, /runs/{id}/approve and
// /runs/{id}/cancel.
func TestCreateRun(t *testing.T) {
	var got recorded
	run, err := recordServer(t, "run_create.json", &got).CreateRun(&types.CreateRunRequest{
		Type: "TRACKED", StackID: "s1", RuntimeVariables: map[string]string{"TF_VAR_x": "a,b"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.method != "POST" || got.path != "/api/v1/runs" {
		t.Errorf("request = %s %s", got.method, got.path)
	}
	sameJSON(t, "create body", `{"type":"TRACKED","stack_id":"s1","runtime_variables":{"TF_VAR_x":"a,b"}}`, json.RawMessage(got.body))
	if run.RunID != "65f0c0ffee0000000000f002" || run.Status != "QUEUED" || run.Type != "TRACKED" || !run.RequiresApproval {
		t.Errorf("run = %+v", run)
	}
	sameJSON(t, "create response", readFixture(t, "run_create.json"), run)
}

func TestCreateRunWithoutVariables(t *testing.T) {
	var got recorded
	if _, err := recordServer(t, "run_create.json", &got).CreateRun(&types.CreateRunRequest{Type: "TASK", StackID: "s1"}); err != nil {
		t.Fatal(err)
	}
	sameJSON(t, "create body", `{"type":"TASK","stack_id":"s1"}`, json.RawMessage(got.body))
}

func TestApproveRun(t *testing.T) {
	for _, fixture := range []string{"run_approve_partial.json", "run_approve_quorum.json"} {
		var got recorded
		approval, err := recordServer(t, fixture, &got).ApproveRun("65f0c0ffee0000000000f001")
		if err != nil {
			t.Fatal(err)
		}
		if got.method != "POST" || got.path != "/api/v1/runs/65f0c0ffee0000000000f001/approve" || len(got.body) != 0 {
			t.Errorf("%s: request = %s %s body %q, want POST .../approve with no body", fixture, got.method, got.path, got.body)
		}
		if approval.RequiredApprovals != 2 || approval.ApprovalsCounted == 0 {
			t.Errorf("%s: approval = %+v", fixture, approval)
		}
		sameJSON(t, fixture, readFixture(t, fixture), approval)
	}
}

func TestCancelRun(t *testing.T) {
	var got recorded
	cancel, err := recordServer(t, "run_cancel_requested.json", &got).CancelRun("65f0c0ffee0000000000f001")
	if err != nil {
		t.Fatal(err)
	}
	if got.method != "POST" || got.path != "/api/v1/runs/65f0c0ffee0000000000f001/cancel" || len(got.body) != 0 {
		t.Errorf("request = %s %s body %q", got.method, got.path, got.body)
	}
	if cancel.Action != "cancel_requested" || cancel.GraceDeadline == nil || *cancel.GraceDeadline != "2026-12-10T12:11:00Z" {
		t.Errorf("cancel = %+v", cancel)
	}
	sameJSON(t, "cancel", readFixture(t, "run_cancel_requested.json"), cancel)
}

// GET /api/v1/runs/{id}/logs answers text/plain.
func TestGetRunLogsReturnsTextUnchanged(t *testing.T) {
	const logs = "Initializing...\n\x1b[32mApply complete!\x1b[0m\n{\"not\":\"json\"}\nno newline at end"
	var path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.Method + " " + r.URL.Path
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(logs))
	}))
	defer server.Close()

	got, err := NewWithToken("zenfra_synthetic_key").withBaseURL(server.URL).GetRunLogs("r1")
	if err != nil {
		t.Fatal(err)
	}
	if path != "GET /api/v1/runs/r1/logs" || got != logs {
		t.Errorf("request %s, logs %q, want the body unchanged", path, got)
	}
}

func strPtr(s string) *string { return &s }

// The bodies are those of POST /spaces, PUT /spaces/{id}, POST /bundles and
// PUT /bundles/{id}.
func TestSpaceAndBundleWriteBodies(t *testing.T) {
	t.Run("space create", func(t *testing.T) {
		var got recorded
		space, err := recordServer(t, "space.json", &got).CreateSpace(&types.CreateSpaceRequest{Name: "Production", Slug: "production", ParentID: "p1"})
		if err != nil {
			t.Fatal(err)
		}
		if got.method != "POST" || got.path != "/api/v1/spaces" || space.Slug != "production" {
			t.Errorf("request %s %s, space %+v", got.method, got.path, space)
		}
		sameJSON(t, "body", `{"name":"Production","slug":"production","parent_id":"p1"}`, json.RawMessage(got.body))
	})
	t.Run("space update empty description", func(t *testing.T) {
		var got recorded
		if _, err := recordServer(t, "space.json", &got).UpdateSpace("c1", &types.UpdateSpaceRequest{Description: strPtr("")}); err != nil {
			t.Fatal(err)
		}
		if got.method != "PUT" || got.path != "/api/v1/spaces/c1" {
			t.Errorf("request %s %s", got.method, got.path)
		}
		sameJSON(t, "body", `{"description":""}`, json.RawMessage(got.body))
	})
	t.Run("bundle create", func(t *testing.T) {
		var got recorded
		bundle, err := recordServer(t, "bundle.json", &got).CreateBundle(&types.CreateBundleRequest{Name: "AWS credentials", Slug: "aws-credentials"})
		if err != nil {
			t.Fatal(err)
		}
		if got.method != "POST" || got.path != "/api/v1/bundles" || bundle.Slug != "aws-credentials" {
			t.Errorf("request %s %s, bundle %+v", got.method, got.path, bundle)
		}
		sameJSON(t, "body", `{"name":"AWS credentials","slug":"aws-credentials","description":""}`, json.RawMessage(got.body))
	})
}

// PUT /bundles/{id} answers {"message": ...}, not a bundle.
func TestUpdateBundleDecodesAcknowledgment(t *testing.T) {
	var got recorded
	ack, err := recordServer(t, "bundle_update.json", &got).UpdateBundle("b1", &types.UpdateBundleRequest{Description: strPtr("new")})
	if err != nil {
		t.Fatal(err)
	}
	if got.method != "PUT" || got.path != "/api/v1/bundles/b1" {
		t.Errorf("request %s %s", got.method, got.path)
	}
	sameJSON(t, "body", `{"description":"new"}`, json.RawMessage(got.body))
	if ack.Message != "bundle updated successfully" {
		t.Errorf("ack = %+v", ack)
	}
	sameJSON(t, "ack", readFixture(t, "bundle_update.json"), ack)
}

// The body is that of POST /stacks, with an iac object and a raw_git source.
func TestCreateStackBody(t *testing.T) {
	src := types.StackSource{Type: "raw_git", RawGit: &types.StackSourceRawGit{
		URL: "https://git.example.test/infra.git", Ref: types.StackSourceRef{Type: "branch", Name: "main"}, Path: "network",
	}}
	cases := []struct {
		name string
		req  types.CreateStackRequest
		want string
	}{
		{"minimal", types.CreateStackRequest{SpaceID: "c1", Name: "network", IAC: types.IACTool{Engine: "opentofu", Version: "1.8.0"}, Source: src,
			StateManagement: types.StackStateManagement{Mode: "managed"}},
			`{"space_id":"c1","name":"network","state_management":{"mode":"managed"},"iac":{"engine":"opentofu","version":"1.8.0"},
			  "source":{"type":"raw_git","raw_git":{"url":"https://git.example.test/infra.git","ref":{"type":"branch","name":"main"},"path":"network"}}}`},
		{"slug and pool", types.CreateStackRequest{SpaceID: "c1", Name: "network", Slug: "net", WorkerPoolID: "e1", IAC: types.IACTool{Engine: "terraform", Version: "1.9.0"}, Source: src,
			StateManagement: types.StackStateManagement{Mode: "external"}},
			`{"space_id":"c1","name":"network","slug":"net","worker_pool_id":"e1","state_management":{"mode":"external"},"iac":{"engine":"terraform","version":"1.9.0"},
			  "source":{"type":"raw_git","raw_git":{"url":"https://git.example.test/infra.git","ref":{"type":"branch","name":"main"},"path":"network"}}}`},
	}
	for _, c := range cases {
		var got recorded
		stack, err := recordServer(t, "stack.json", &got).CreateStack(&c.req)
		if err != nil {
			t.Fatal(err)
		}
		if got.method != "POST" || got.path != "/api/v1/stacks" || stack.Slug != "network" {
			t.Errorf("%s: request %s %s, stack %+v", c.name, got.method, got.path, stack)
		}
		sameJSON(t, c.name, c.want, json.RawMessage(got.body))
	}
}

// PUT /stacks/{id}/source takes {"source": ...} and answers the source and
// the triggers, not a stack.
func TestUpdateStackSource(t *testing.T) {
	src := types.StackSource{Type: "vcs", VCS: &types.StackSourceVCS{Provider: "gitlab", IntegrationID: "a101",
		RepositoryID: "a201", Ref: types.StackSourceRef{Type: "branch", Name: "release"}, Path: "infra"}}
	var got recorded
	updated, err := recordServer(t, "stack_source_update.json", &got).UpdateStackSource("d1", &src)
	if err != nil {
		t.Fatal(err)
	}
	if got.method != "PUT" || got.path != "/api/v1/stacks/d1/source" {
		t.Errorf("request %s %s", got.method, got.path)
	}
	sameJSON(t, "body", `{"source":{"type":"vcs","vcs":{"provider":"gitlab","integration_id":"a101",
		"repository_id":"a201","ref":{"type":"branch","name":"release"},"path":"infra"}}}`, json.RawMessage(got.body))
	if updated.Source.VCS == nil || updated.Source.VCS.RepositoryID != "65f0c0ffee0000000000a201" ||
		!updated.Triggers.OnPush.Enabled || updated.Triggers.OnPullRequest.Enabled {
		t.Errorf("updated = %+v", updated)
	}
	sameJSON(t, "answer", readFixture(t, "stack_source_update.json"), updated)
}

// The bodies and answers are those of POST /worker-pools and
// PATCH /worker-pools/{id}.
func TestCreateWorkerPool(t *testing.T) {
	var got recorded
	created, err := recordServer(t, "worker_pool_create.json", &got).CreateWorkerPool(&types.CreateWorkerPoolRequest{Name: "private-eu"})
	if err != nil {
		t.Fatal(err)
	}
	if got.method != "POST" || got.path != "/api/v1/worker-pools" {
		t.Errorf("request %s %s", got.method, got.path)
	}
	sameJSON(t, "body", `{"name":"private-eu"}`, json.RawMessage(got.body))
	if created.APIKey != "synthetic-pool-key-0001" || created.Pool.PoolType != "PRIVATE" || created.Pool.Name != "private-eu" {
		t.Errorf("created = %+v", created)
	}
	sameJSON(t, "answer", readFixture(t, "worker_pool_create.json"), created)
}

func TestUpdateWorkerPoolIsPatch(t *testing.T) {
	var got recorded
	inactive := false
	pool, err := recordServer(t, "worker_pool.json", &got).UpdateWorkerPool("e1", &types.UpdateWorkerPoolRequest{Active: &inactive})
	if err != nil {
		t.Fatal(err)
	}
	if got.method != "PATCH" || got.path != "/api/v1/worker-pools/e1" || pool.ID != "65f0c0ffee0000000000e001" {
		t.Errorf("request %s %s, pool %+v", got.method, got.path, pool)
	}
	sameJSON(t, "body", `{"active":false}`, json.RawMessage(got.body))
}

// A final "/" on the endpoint is dropped; a path prefix stays.
func TestEndpointPathJoin(t *testing.T) {
	var path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_, _ = w.Write([]byte(readFixture(t, "users_me.json")))
	}))
	defer server.Close()

	for endpoint, want := range map[string]string{
		server.URL + "/":        "/api/v1/users/me",
		server.URL + "//":       "/api/v1/users/me",
		server.URL + "/zenfra/": "/zenfra/api/v1/users/me",
		server.URL + "/zenfra":  "/zenfra/api/v1/users/me",
	} {
		viper.Reset()
		config.InitDefaults()
		viper.Set("api_url", endpoint)
		for name, c := range map[string]*Client{"New": func() *Client { t.Setenv("ZENFRA_API_TOKEN", "zenfra_synthetic_key"); return New() }(), "NewWithToken": NewWithToken("zenfra_synthetic_key")} {
			path = ""
			if _, err := c.GetMe(); err != nil {
				t.Fatalf("%s %s: %v", name, endpoint, err)
			}
			if path != want {
				t.Errorf("%s %s: path %q, want %q", name, endpoint, path, want)
			}
		}
	}
	viper.Reset()
}

// No state_management block is the legacy answer: managed. A present block
// gives its mode as it is, so {} or an unknown mode never reads as managed.
// The re-encoded stack is still the API object, with or without the block.
func TestStackStateMode(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"no block", readFixture(t, "stack.json"), "managed"},
		{"external", readFixture(t, "stack_external.json"), "external"},
		{"empty block", `{"id":"d1","state_management":{},"extra":1}`, ""},
		{"unknown mode", `{"id":"d1","state_management":{"mode":"hybrid"}}`, "hybrid"},
	}
	for _, c := range cases {
		var s types.Stack
		if err := json.Unmarshal([]byte(c.body), &s); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := s.StateMode(); got != c.want {
			t.Errorf("%s: StateMode() = %q, want %q", c.name, got, c.want)
		}
		sameJSON(t, c.name, c.body, s)
	}
}
