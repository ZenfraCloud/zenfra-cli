package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/ZenfraCloud/zenfra-cli/internal/auth"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// apiRequest is one request the test server received.
type apiRequest struct {
	Method, Path, Query, Auth string
	Body                      map[string]any
}

// testAPI is an httptest server that records requests and answers with a fixed status and body.
type testAPI struct {
	*httptest.Server
	mu       sync.Mutex
	requests []apiRequest
}

func newTestAPI(t *testing.T, status int, body string) *testAPI {
	t.Helper()
	return newTestAPIFunc(t, func(apiRequest) (int, string) { return status, body })
}

// newTestAPIFunc answers each request with what respond returns for it.
func newTestAPIFunc(t *testing.T, respond func(apiRequest) (int, string)) *testAPI {
	t.Helper()
	api := &testAPI{}
	api.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		req := apiRequest{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Auth: r.Header.Get("Authorization")}
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &req.Body)
		}
		api.mu.Lock()
		api.requests = append(api.requests, req)
		api.mu.Unlock()
		status, body := respond(req)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(api.Close)
	return api
}

func (a *testAPI) Requests() []apiRequest {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]apiRequest(nil), a.requests...)
}

// origin is the credentials "endpoint" value for this server.
func (a *testAPI) origin() string {
	u, _ := url.Parse(a.URL)
	return auth.Origin(u)
}

// testEnv gives a command an isolated HOME, no key from the environment and
// endpoint as api_url. It returns the HOME directory.
func testEnv(t *testing.T, endpoint string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ZENFRA_API_TOKEN", "")
	t.Setenv("ZENFRA_API_ENDPOINT", endpoint)
	return home
}

// resetFlags puts every flag back to its default: cobra keeps flag values between Execute calls.
func resetFlags(c *cobra.Command) {
	c.SilenceUsage = false // stack create sets it on a state mode mismatch
	reset := func(f *pflag.Flag) {
		if sv, ok := f.Value.(pflag.SliceValue); ok {
			_ = sv.Replace(nil)
		} else {
			_ = f.Value.Set(f.DefValue)
		}
		f.Changed = false
	}
	c.Flags().VisitAll(reset)
	c.PersistentFlags().VisitAll(reset)
	for _, sub := range c.Commands() {
		resetFlags(sub)
	}
}

// runCLI runs the root command with args and returns what it wrote to stdout and stderr.
func runCLI(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	resetFlags(rootCmd)
	viper.Reset()
	_ = viper.BindPFlag("output", rootCmd.PersistentFlags().Lookup("output"))

	var errBuf bytes.Buffer
	rootCmd.SetErr(&errBuf)
	rootCmd.SetArgs(args)

	r, w, pipeErr := os.Pipe()
	if pipeErr != nil {
		t.Fatal(pipeErr)
	}
	origStdout := os.Stdout
	os.Stdout = w
	outC := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		outC <- string(b)
	}()
	err = rootCmd.Execute()
	_ = w.Close()
	os.Stdout = origStdout
	return <-outC, errBuf.String(), err
}

// usersMe is a GET /users/me answer.
const usersMe = `{"id":"65f0c0ffee0000000000a001","email":"dev@example.test","name":"Dev User",
"organization_id":"65f0c0ffee0000000000b001","role":"admin","email_verified":true,
"organization":{"id":"65f0c0ffee0000000000b001","name":"Example Org","slug":"example-org","plan":"growth"}}`

// readKeyMust replaces the hidden prompt for one test.
func readKeyMust(t *testing.T, key string, called *bool) {
	t.Helper()
	orig := readKey
	readKey = func(*cobra.Command) (string, error) {
		*called = true
		return key, nil
	}
	t.Cleanup(func() { readKey = orig })
}

func readCreds(t *testing.T, home string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(home, ".zenfra", "credentials"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestLoginTokenFlagWinsOverEnvAndPrompt(t *testing.T) {
	api := newTestAPI(t, http.StatusOK, usersMe)
	home := testEnv(t, api.URL)
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_env_key")
	var prompted bool
	readKeyMust(t, "zenfra_prompt_key", &prompted)

	stdout, stderr, err := runCLI(t, "login", "--token", "zenfra_flag_key")
	if err != nil {
		t.Fatal(err)
	}
	reqs := api.Requests()
	if len(reqs) != 1 || reqs[0].Method != "GET" || reqs[0].Path != "/api/v1/users/me" || reqs[0].Auth != "Bearer zenfra_flag_key" {
		t.Errorf("requests = %+v, want one GET /api/v1/users/me with the flag key", reqs)
	}
	if prompted {
		t.Error("prompted although --token was given")
	}
	creds := readCreds(t, home)
	if creds["access_token"] != "zenfra_flag_key" || creds["token_type"] != "Bearer" || creds["endpoint"] != api.origin() {
		t.Errorf("credentials = %v", creds)
	}
	if _, ok := creds["expires_in"]; ok {
		t.Errorf("credentials still have expires_in: %v", creds)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want nothing", stdout)
	}
	if !strings.Contains(stderr, "Logged in as dev@example.test (Example Org)") {
		t.Errorf("stderr = %q", stderr)
	}
	if strings.Contains(stdout+stderr, "zenfra_flag_key") {
		t.Error("output shows the key")
	}
}

func TestLoginEnvWinsOverPrompt(t *testing.T) {
	api := newTestAPI(t, http.StatusOK, usersMe)
	home := testEnv(t, api.URL)
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_env_key")
	var prompted bool
	readKeyMust(t, "zenfra_prompt_key", &prompted)

	if _, _, err := runCLI(t, "login"); err != nil {
		t.Fatal(err)
	}
	if reqs := api.Requests(); len(reqs) != 1 || reqs[0].Auth != "Bearer zenfra_env_key" {
		t.Errorf("requests = %+v, want the env key", reqs)
	}
	if prompted {
		t.Error("prompted although ZENFRA_API_TOKEN was set")
	}
	if creds := readCreds(t, home); creds["access_token"] != "zenfra_env_key" {
		t.Errorf("credentials = %v", creds)
	}
}

func TestLoginPromptWhenNoFlagOrEnv(t *testing.T) {
	api := newTestAPI(t, http.StatusOK, usersMe)
	home := testEnv(t, api.URL)
	var prompted bool
	readKeyMust(t, "zenfra_prompt_key", &prompted)

	if _, _, err := runCLI(t, "login"); err != nil {
		t.Fatal(err)
	}
	if !prompted {
		t.Error("did not prompt")
	}
	if reqs := api.Requests(); len(reqs) != 1 || reqs[0].Auth != "Bearer zenfra_prompt_key" {
		t.Errorf("requests = %+v, want the prompt key", reqs)
	}
	if creds := readCreds(t, home); creds["access_token"] != "zenfra_prompt_key" {
		t.Errorf("credentials = %v", creds)
	}
}

// The check sends the candidate key only, never the stored one.
func TestLoginCheckUsesCandidateNotStoredKey(t *testing.T) {
	api := newTestAPI(t, http.StatusOK, usersMe)
	testEnv(t, api.URL)
	if err := auth.StoreCredentials(&auth.Credentials{AccessToken: "zenfra_old_key", TokenType: "Bearer", Endpoint: api.origin()}); err != nil {
		t.Fatal(err)
	}

	if _, _, err := runCLI(t, "login", "--token", "zenfra_new_key"); err != nil {
		t.Fatal(err)
	}
	for _, r := range api.Requests() {
		if r.Auth != "Bearer zenfra_new_key" {
			t.Errorf("request with Authorization %q, want only the candidate key", r.Auth)
		}
	}
}

func TestLoginFailedCheckKeepsOldCredentials(t *testing.T) {
	api := newTestAPI(t, http.StatusUnauthorized, `{"error":"unauthenticated","message":"invalid token"}`)
	home := testEnv(t, api.URL)
	if err := auth.StoreCredentials(&auth.Credentials{AccessToken: "zenfra_old_key", TokenType: "Bearer", Endpoint: api.origin()}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".zenfra", "credentials")
	before, _ := os.ReadFile(path)

	_, stderr, err := runCLI(t, "login", "--token", "zenfra_bad_key")
	if err == nil {
		t.Fatal("want an error for a key the API refuses")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Errorf("credentials changed after a failed check:\nbefore %s\nafter  %s", before, after)
	}
	if !strings.Contains(err.Error(), "invalid token") {
		t.Errorf("err = %v, want the server message", err)
	}
	if strings.Contains(err.Error()+stderr, "zenfra_bad_key") {
		t.Error("output shows the key")
	}
}

func TestLoginRefusesKeyWithoutPrefixBeforeHTTP(t *testing.T) {
	api := newTestAPI(t, http.StatusOK, usersMe)
	home := testEnv(t, api.URL)

	_, _, err := runCLI(t, "login", "--token", "not-a-zenfra-key")
	if err == nil {
		t.Fatal("want an error for a key without the zenfra_ prefix")
	}
	if n := len(api.Requests()); n != 0 {
		t.Errorf("server got %d requests", n)
	}
	if _, statErr := os.Stat(filepath.Join(home, ".zenfra", "credentials")); !os.IsNotExist(statErr) {
		t.Errorf("credentials file exists after a refused key: %v", statErr)
	}
	if strings.Contains(err.Error(), "not-a-zenfra-key") {
		t.Error("error shows the input")
	}
}

func TestLoginShowsOrganizationIDWithoutName(t *testing.T) {
	api := newTestAPI(t, http.StatusOK, `{"id":"u1","email":"dev@example.test","organization_id":"65f0c0ffee0000000000b001","role":"member"}`)
	testEnv(t, api.URL)

	_, stderr, err := runCLI(t, "login", "--token", "zenfra_flag_key")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr, "Logged in as dev@example.test (65f0c0ffee0000000000b001)") {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestLogoutWithEnvKeySaysItIsStillActive(t *testing.T) {
	api := newTestAPI(t, http.StatusOK, `{}`)
	home := testEnv(t, api.URL)
	if err := auth.StoreCredentials(&auth.Credentials{AccessToken: "zenfra_old_key", TokenType: "Bearer", Endpoint: api.origin()}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ZENFRA_API_TOKEN", "zenfra_env_key")

	stdout, stderr, err := runCLI(t, "logout")
	if err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(filepath.Join(home, ".zenfra", "credentials")); !os.IsNotExist(statErr) {
		t.Errorf("credentials file still exists: %v", statErr)
	}
	if !strings.Contains(stderr, "ZENFRA_API_TOKEN") {
		t.Errorf("stderr = %q, want a note that ZENFRA_API_TOKEN is still active", stderr)
	}
	if stdout != "" || strings.Contains(stderr, "zenfra_env_key") {
		t.Errorf("stdout = %q, stderr = %q", stdout, stderr)
	}
	if n := len(api.Requests()); n != 0 {
		t.Errorf("logout sent %d requests", n)
	}
}

func TestLogoutWithoutEnvKey(t *testing.T) {
	api := newTestAPI(t, http.StatusOK, `{}`)
	testEnv(t, api.URL)

	_, stderr, err := runCLI(t, "logout")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stderr, "ZENFRA_API_TOKEN") {
		t.Errorf("stderr = %q, want no env note", stderr)
	}
}

// An endpoint written with a final "/" must not give //api/v1 paths.
func TestEndpointWithTrailingSlash(t *testing.T) {
	t.Run("whoami with the env key", func(t *testing.T) {
		api := newTestAPI(t, http.StatusOK, usersMe)
		testEnv(t, api.URL+"/")
		t.Setenv("ZENFRA_API_TOKEN", "zenfra_env_key")
		if _, _, err := runCLI(t, "whoami"); err != nil {
			t.Fatal(err)
		}
		reqs := api.Requests()
		if len(reqs) != 1 || reqs[0].Path != "/api/v1/users/me" || reqs[0].Auth != "Bearer zenfra_env_key" {
			t.Errorf("requests = %+v, want one /api/v1/users/me with the env key", reqs)
		}
	})
	t.Run("login then whoami with the stored key", func(t *testing.T) {
		api := newTestAPI(t, http.StatusOK, usersMe)
		testEnv(t, api.URL+"/")
		if _, _, err := runCLI(t, "login", "--token", "zenfra_stored_key"); err != nil {
			t.Fatal(err)
		}
		if _, _, err := runCLI(t, "whoami"); err != nil {
			t.Fatal(err)
		}
		reqs := api.Requests()
		if len(reqs) != 2 {
			t.Fatalf("requests = %+v, want 2", reqs)
		}
		for _, r := range reqs {
			if r.Path != "/api/v1/users/me" || r.Auth != "Bearer zenfra_stored_key" {
				t.Errorf("request = %+v, want /api/v1/users/me with the stored key", r)
			}
		}
	})
}
