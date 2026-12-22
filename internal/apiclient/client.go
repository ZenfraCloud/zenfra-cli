// Package apiclient is the HTTP client for the Zenfra API. It creates
// requests, authenticates them and parses the responses.
package apiclient

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ZenfraCloud/zenfra-cli/internal/auth"
	"github.com/ZenfraCloud/zenfra-cli/internal/config"
	"github.com/ZenfraCloud/zenfra-cli/pkg/types"
)

// Version is the CLI version; main sets it before any request.
var Version = "dev"

// stderr receives warnings, so stdout stays parseable in -o json/yaml.
var stderr io.Writer = os.Stderr

// deprecationWarned makes the deprecation warning appear once for each command (process).
var deprecationWarned atomic.Bool

type Client struct {
	httpClient *http.Client
	baseURL    string
	token      string
	tokenErr   error // why there is no key; DoRequest sends nothing then
}

// apiBase is the configured endpoint without a final "/", so that joining
// "/api/v1/..." gives one slash; a path prefix in the endpoint stays.
func apiBase() string {
	return strings.TrimRight(config.GetAPIURL(), "/")
}

// New uses the key from ZENFRA_API_TOKEN, else from the stored file.
func New() *Client {
	token, err := auth.Token(config.GetAPIURL())
	return &Client{
		httpClient: newHTTPClient(),
		baseURL:    apiBase(),
		token:      token,
		tokenErr:   err,
	}
}

// NewWithToken uses only the given key: login checks a candidate key with it.
func NewWithToken(token string) *Client {
	return &Client{
		httpClient: newHTTPClient(),
		baseURL:    apiBase(),
		token:      token,
	}
}

func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 30 * time.Second,
		// The API key goes only to the origin it is meant for. Go's own rule
		// compares only the host name, so a scheme or port change keeps the key.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("stopped after 10 redirects")
			}
			if !sameOrigin(via[0].URL, req.URL) {
				return errors.New("refused a redirect to a different origin")
			}
			return nil
		},
	}
}

// keyTransportAllowed is true for HTTPS, and for plain HTTP only to a loopback
// host (local tests and a local API). The redirect check keeps the same origin.
func keyTransportAllowed(u *url.URL) bool {
	if u.Scheme == "https" {
		return true
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// sameOrigin compares scheme, host and effective port (see auth.Origin).
func sameOrigin(a, b *url.URL) bool {
	return auth.Origin(a) == auth.Origin(b)
}

// APIError is an answer with HTTP status 400 or more. Code is the wire code
// of the body ("error", else "code"). A command chooses a hint by Status and
// Code, never by the English text.
type APIError struct {
	Status int
	Code   string
	text   string
	cause  error // set when the error body could not be read
}

func (e *APIError) Error() string { return e.text }
func (e *APIError) Unwrap() error { return e.cause }

func (c *Client) DoRequest(method, path string, body interface{}) ([]byte, error) {
	data, _, err := c.doRequest(method, path, body)
	return data, err
}

// doRequest is DoRequest that also gives the HTTP status of an answer below 400.
func (c *Client) doRequest(method, path string, body interface{}) (data []byte, status int, err error) {
	if c.tokenErr != nil {
		return nil, 0, fmt.Errorf("%w. Run 'zenfra login' or set %s", c.tokenErr, auth.TokenEnv)
	}
	token := c.token
	// The server controls error bodies and redirect targets; never print the key from them.
	defer func() {
		if err == nil || token == "" {
			return
		}
		var apiErr *APIError
		if errors.As(err, &apiErr) {
			apiErr.text = strings.ReplaceAll(apiErr.text, token, "[redacted]")
			apiErr.Code = strings.ReplaceAll(apiErr.Code, token, "[redacted]")
			return
		}
		if strings.Contains(err.Error(), token) {
			err = errors.New(strings.ReplaceAll(err.Error(), token, "[redacted]"))
		}
	}()

	var bodyReader io.Reader

	if body != nil {
		jsonData, err := json.Marshal(body)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to marshal request body: %w", err)
		}
		bodyReader = bytes.NewBuffer(jsonData)
	}

	req, err := http.NewRequest(method, c.baseURL+path, bodyReader)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to create request: %w", err)
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("User-Agent", fmt.Sprintf("zenfra-cli/%s (%s/%s)", Version, runtime.GOOS, runtime.GOARCH))

	if token != "" {
		if !keyTransportAllowed(req.URL) {
			return nil, 0, fmt.Errorf("refused to send the API key over plain HTTP to %s: use an https:// endpoint", req.URL.Host)
		}
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	// Fixed text: the header value is server-controlled and is never echoed to the terminal.
	if resp.Header.Get("Deprecation") != "" && deprecationWarned.CompareAndSwap(false, true) {
		_, _ = fmt.Fprintln(stderr, "Warning: the Zenfra API marks a request of this command as deprecated. Update zenfra-cli.")
	}

	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		text := fmt.Sprintf("failed to read response: %v", err)
		if resp.StatusCode >= 400 {
			return nil, 0, &APIError{Status: resp.StatusCode, text: text, cause: err}
		}
		return nil, 0, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode >= 400 {
		msg := errorMessage(responseBody)
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		apiErr := &APIError{Status: resp.StatusCode, Code: errorCode(responseBody)}
		// A 401 keeps the stored credentials: the user decides when to log in again.
		if resp.StatusCode == http.StatusUnauthorized {
			apiErr.text = fmt.Sprintf("API error (401): %s. Run 'zenfra login'", msg)
			return nil, 0, apiErr
		}
		if resp.StatusCode == http.StatusForbidden {
			msg += neededRoleHint(responseBody, resp.Header.Get("WWW-Authenticate"))
		}
		apiErr.text = fmt.Sprintf("API error (%d): %s", resp.StatusCode, msg)
		return nil, 0, apiErr
	}

	return responseBody, resp.StatusCode, nil
}

// roleScope reads the needed role from the scope parameter of a 403
// challenge; the boundary keeps a parameter such as x-scope from matching.
var roleScope = regexp.MustCompile(`(?:^|[\s,])scope="role:(read|write|admin)"`)

// neededRoleHint names the key role a 403 insufficient_role asks for. Only a
// known role is named: the header is server-controlled and never echoed.
func neededRoleHint(body []byte, challenge string) string {
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &e) != nil || e.Error != "insufficient_role" {
		return ""
	}
	m := roleScope.FindStringSubmatch(challenge)
	if m == nil {
		return ""
	}
	role := strings.ToUpper(m[1][:1]) + m[1][1:]
	return fmt.Sprintf(". This command needs an API key with at least the %s role. "+
		"The role of an API key is set when the key is created, and a key never has more than "+
		"the role of the user who created it", role)
}

// decodeList reads the array under key of a list response. A response without
// the key is an error, never an empty list; an empty or null array is an empty
// (non-nil) list, so -o json prints []. Unknown keys such as pagination are ignored.
func decodeList[T any](data []byte, key string) ([]T, error) {
	var wrapper map[string]json.RawMessage
	if err := json.Unmarshal(data, &wrapper); err != nil {
		return nil, fmt.Errorf("failed to parse the list response: %w", err)
	}
	raw, ok := wrapper[key]
	if !ok {
		return nil, fmt.Errorf("unexpected API response: no %q list", key)
	}
	items := []T{}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("failed to parse the %q list: %w", key, err)
	}
	if items == nil {
		items = []T{}
	}
	return items, nil
}

// withFilter adds one escaped query parameter when value is set.
func withFilter(path, name, value string) string {
	if value == "" {
		return path
	}
	return path + "?" + url.Values{name: {value}}.Encode()
}

// errorMessage reads the backend error shapes {"code","message"} and
// {"error"[,"message"]}: message, else error, else the raw body.
func errorMessage(body []byte) string {
	var e struct {
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil {
		if e.Message != "" {
			return e.Message
		}
		if e.Error != "" {
			return e.Error
		}
	}
	return strings.TrimSpace(string(body))
}

// errorCode is the wire code of an error body: the first non-empty string of
// error, then code, else empty. Each field is decoded on its own, so a field
// of another type neither hides the other nor changes the message.
func errorCode(body []byte) string {
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil {
		return ""
	}
	for _, key := range []string{"error", "code"} {
		var v string
		if json.Unmarshal(fields[key], &v) == nil && v != "" {
			return v
		}
	}
	return ""
}

func (c *Client) GetMe() (*types.User, error) {
	data, err := c.DoRequest("GET", "/api/v1/users/me", nil)
	if err != nil {
		return nil, err
	}

	var user types.User
	if err := json.Unmarshal(data, &user); err != nil {
		return nil, fmt.Errorf("failed to parse user response: %w", err)
	}

	return &user, nil
}

func (c *Client) GetOrganizationDetails() (*types.Organization, error) {
	data, err := c.DoRequest("GET", "/api/v1/organizations/current", nil)
	if err != nil {
		return nil, err
	}

	var org types.Organization
	if err := json.Unmarshal(data, &org); err != nil {
		return nil, fmt.Errorf("failed to parse organization response: %w", err)
	}

	return &org, nil
}

func (c *Client) ListSpaces() ([]types.Space, error) {
	data, err := c.DoRequest("GET", "/api/v1/spaces", nil)
	if err != nil {
		return nil, err
	}
	return decodeList[types.Space](data, "spaces")
}

func (c *Client) GetSpaceDetails(id string) (*types.Space, error) {
	data, err := c.DoRequest("GET", fmt.Sprintf("/api/v1/spaces/%s", id), nil)
	if err != nil {
		return nil, err
	}

	var space types.Space
	if err := json.Unmarshal(data, &space); err != nil {
		return nil, fmt.Errorf("failed to parse space response: %w", err)
	}

	return &space, nil
}

func (c *Client) ListStacks(spaceID string) ([]types.Stack, error) {
	data, err := c.DoRequest("GET", withFilter("/api/v1/stacks", "space_id", spaceID), nil)
	if err != nil {
		return nil, err
	}
	return decodeList[types.Stack](data, "stacks")
}

func (c *Client) GetStackDetails(id string) (*types.Stack, error) {
	data, err := c.DoRequest("GET", fmt.Sprintf("/api/v1/stacks/%s", id), nil)
	if err != nil {
		return nil, err
	}

	var stack types.Stack
	if err := json.Unmarshal(data, &stack); err != nil {
		return nil, fmt.Errorf("failed to parse stack response: %w", err)
	}

	return &stack, nil
}

// ListStackBundles returns the explicit attachments, then the bundles that
// attach by label (source "auto"), in one slice.
func (c *Client) ListStackBundles(stackID string) ([]types.StackBundle, error) {
	data, err := c.DoRequest("GET", fmt.Sprintf("/api/v1/stacks/%s/bundles", stackID), nil)
	if err != nil {
		return nil, err
	}
	explicit, err := decodeList[types.StackBundle](data, "attachments")
	if err != nil {
		return nil, err
	}
	auto, err := decodeList[types.StackBundle](data, "auto_attached")
	if err != nil {
		return nil, err
	}
	return append(explicit, auto...), nil
}

func (c *Client) ListRuns(stackID string) ([]types.Run, error) {
	data, err := c.DoRequest("GET", withFilter("/api/v1/runs", "stack_id", stackID), nil)
	if err != nil {
		return nil, err
	}
	return decodeList[types.Run](data, "runs")
}

func (c *Client) GetRunDetails(id string) (*types.Run, error) {
	data, err := c.DoRequest("GET", fmt.Sprintf("/api/v1/runs/%s", id), nil)
	if err != nil {
		return nil, err
	}

	var run types.Run
	if err := json.Unmarshal(data, &run); err != nil {
		return nil, fmt.Errorf("failed to parse run response: %w", err)
	}

	return &run, nil
}

func (c *Client) ListBundles() ([]types.Bundle, error) {
	data, err := c.DoRequest("GET", "/api/v1/bundles", nil)
	if err != nil {
		return nil, err
	}
	return decodeList[types.Bundle](data, "bundles")
}

func (c *Client) GetBundleDetails(id string) (*types.Bundle, error) {
	data, err := c.DoRequest("GET", fmt.Sprintf("/api/v1/bundles/%s", id), nil)
	if err != nil {
		return nil, err
	}

	var bundle types.Bundle
	if err := json.Unmarshal(data, &bundle); err != nil {
		return nil, fmt.Errorf("failed to parse bundle response: %w", err)
	}

	return &bundle, nil
}

func (c *Client) ListWorkerPools() ([]types.WorkerPool, error) {
	data, err := c.DoRequest("GET", "/api/v1/worker-pools", nil)
	if err != nil {
		return nil, err
	}
	return decodeList[types.WorkerPool](data, "pools")
}

func (c *Client) GetWorkerPoolDetails(id string) (*types.WorkerPool, error) {
	data, err := c.DoRequest("GET", fmt.Sprintf("/api/v1/worker-pools/%s", id), nil)
	if err != nil {
		return nil, err
	}

	var pool types.WorkerPool
	if err := json.Unmarshal(data, &pool); err != nil {
		return nil, fmt.Errorf("failed to parse worker pool response: %w", err)
	}

	return &pool, nil
}

// CRUD operations for Spaces

func (c *Client) CreateSpace(req *types.CreateSpaceRequest) (*types.Space, error) {
	data, err := c.DoRequest("POST", "/api/v1/spaces", req)
	if err != nil {
		return nil, err
	}

	var space types.Space
	if err := json.Unmarshal(data, &space); err != nil {
		return nil, fmt.Errorf("failed to parse space response: %w", err)
	}

	return &space, nil
}

func (c *Client) UpdateSpace(id string, req *types.UpdateSpaceRequest) (*types.Space, error) {
	data, err := c.DoRequest("PUT", fmt.Sprintf("/api/v1/spaces/%s", id), req)
	if err != nil {
		return nil, err
	}

	var space types.Space
	if err := json.Unmarshal(data, &space); err != nil {
		return nil, fmt.Errorf("failed to parse space response: %w", err)
	}

	return &space, nil
}

func (c *Client) DeleteSpace(id string) error {
	_, err := c.DoRequest("DELETE", fmt.Sprintf("/api/v1/spaces/%s", id), nil)
	return err
}

// ListVCSRepositories returns all repositories of a VCS integration; the API
// does not page this list.
func (c *Client) ListVCSRepositories(integrationID string) ([]types.VCSRepository, error) {
	data, err := c.DoRequest("GET", fmt.Sprintf("/api/v1/vcs/integrations/%s/repos", integrationID), nil)
	if err != nil {
		return nil, err
	}
	return decodeList[types.VCSRepository](data, "repositories")
}

// ListCloudIntegrations returns the cloud integrations of the organization;
// with a space ID, those in scope for a stack in that space (that space and
// its parents, inactive ones included). The API does not page this list.
func (c *Client) ListCloudIntegrations(spaceID string) ([]types.CloudIntegration, error) {
	data, err := c.DoRequest("GET", withFilter("/api/v1/cloud/integrations", "space_id", spaceID), nil)
	if err != nil {
		return nil, err
	}
	return decodeList[types.CloudIntegration](data, "integrations")
}

// wantStatus refuses an answer below 400 with another status than the one
// the handler gives on success: a 202, or a redirect to a page of the same
// origin, does not confirm a write.
func wantStatus(got, want int) error {
	if got != want {
		return fmt.Errorf("unexpected answer: HTTP status %d, not %d", got, want)
	}
	return nil
}

// pathIDs refuses an ID that is empty, a dot segment, or has a path
// delimiter, a percent sign or a backslash: it would change the request
// target, and an attach could then write to another route. The error does not
// repeat the ID: an attachment ID comes from the server and can hold the key.
func pathIDs(ids ...string) error {
	for _, id := range ids {
		if id == "" || id == "." || id == ".." || strings.ContainsAny(id, `/?#%\`) {
			return errors.New(`invalid ID: an ID is one path segment, without /, ?, #, % or \`)
		}
	}
	return nil
}

// withoutRedirects is a copy of c that gives a redirect back as the answer.
// A write is confirmed by its own status, never by that of the request a
// redirect leads to.
func (c *Client) withoutRedirects() *Client {
	hc := *c.httpClient
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	cc := *c
	cc.httpClient = &hc
	return &cc
}

// ListCloudAttachments returns the attachments of a cloud integration; the
// API does not page this list.
func (c *Client) ListCloudAttachments(integrationID string) ([]types.CloudAttachment, error) {
	if err := pathIDs(integrationID); err != nil {
		return nil, err
	}
	data, err := c.DoRequest("GET", fmt.Sprintf("/api/v1/cloud/integrations/%s/attachments", integrationID), nil)
	if err != nil {
		return nil, err
	}
	return decodeList[types.CloudAttachment](data, "attachments")
}

func (c *Client) AttachCloudIntegration(integrationID string, req *types.AttachCloudIntegrationRequest) (*types.CloudAttachment, error) {
	if err := pathIDs(integrationID); err != nil {
		return nil, err
	}
	data, status, err := c.withoutRedirects().doRequest("POST", fmt.Sprintf("/api/v1/cloud/integrations/%s/attachments", integrationID), req)
	if err != nil {
		return nil, err
	}
	if err := wantStatus(status, http.StatusCreated); err != nil {
		return nil, err
	}

	var att types.CloudAttachment
	if err := json.Unmarshal(data, &att); err != nil {
		return nil, fmt.Errorf("failed to parse attachment response: %w", err)
	}

	return &att, nil
}

func (c *Client) DetachCloudIntegration(integrationID, attachmentID string) error {
	if err := pathIDs(integrationID, attachmentID); err != nil {
		return err
	}
	_, status, err := c.withoutRedirects().doRequest("DELETE", fmt.Sprintf("/api/v1/cloud/integrations/%s/attachments/%s", integrationID, attachmentID), nil)
	if err != nil {
		return err
	}
	return wantStatus(status, http.StatusNoContent)
}

// CRUD operations for Stacks

func (c *Client) CreateStack(req *types.CreateStackRequest) (*types.Stack, error) {
	data, err := c.DoRequest("POST", "/api/v1/stacks", req)
	if err != nil {
		return nil, err
	}

	var stack types.Stack
	if err := json.Unmarshal(data, &stack); err != nil {
		return nil, fmt.Errorf("failed to parse stack response: %w", err)
	}

	return &stack, nil
}

// CreateStackConfirmed is CreateStack for a create that a cloud integration
// attach follows: the answer must be the create's own 201, not a redirect or
// a 202, as it says which stack gets the grant.
func (c *Client) CreateStackConfirmed(req *types.CreateStackRequest) (*types.Stack, error) {
	data, status, err := c.withoutRedirects().doRequest("POST", "/api/v1/stacks", req)
	if err != nil {
		return nil, err
	}
	if err := wantStatus(status, http.StatusCreated); err != nil {
		return nil, err
	}

	var stack types.Stack
	if err := json.Unmarshal(data, &stack); err != nil {
		return nil, fmt.Errorf("failed to parse stack response: %w", err)
	}

	return &stack, nil
}

func (c *Client) UpdateStack(id string, req *types.UpdateStackRequest) (*types.Stack, error) {
	data, err := c.DoRequest("PUT", fmt.Sprintf("/api/v1/stacks/%s", id), req)
	if err != nil {
		return nil, err
	}

	var stack types.Stack
	if err := json.Unmarshal(data, &stack); err != nil {
		return nil, fmt.Errorf("failed to parse stack response: %w", err)
	}

	return &stack, nil
}

// UpdateStackSource replaces the source of a stack through
// PUT /stacks/{id}/source, which needs Write on the stack's space, not Admin.
func (c *Client) UpdateStackSource(id string, src *types.StackSource) (*types.StackSourceUpdate, error) {
	data, err := c.DoRequest("PUT", fmt.Sprintf("/api/v1/stacks/%s/source", id), map[string]*types.StackSource{"source": src})
	if err != nil {
		return nil, err
	}

	var updated types.StackSourceUpdate
	if err := json.Unmarshal(data, &updated); err != nil {
		return nil, fmt.Errorf("failed to parse stack source response: %w", err)
	}

	return &updated, nil
}

func (c *Client) DeleteStack(id string) error {
	_, err := c.DoRequest("DELETE", fmt.Sprintf("/api/v1/stacks/%s", id), nil)
	return err
}

// Stack-Bundle Management

func (c *Client) AttachBundleToStack(stackID string, req *types.AttachBundleRequest) error {
	_, err := c.DoRequest("POST", fmt.Sprintf("/api/v1/stacks/%s/bundles", stackID), req)
	return err
}

func (c *Client) DetachBundleFromStack(stackID string, req *types.DetachBundleRequest) error {
	_, err := c.DoRequest("DELETE", fmt.Sprintf("/api/v1/stacks/%s/bundles/%s", stackID, req.BundleID), nil)
	return err
}

// CRUD operations for Bundles

func (c *Client) CreateBundle(req *types.CreateBundleRequest) (*types.Bundle, error) {
	data, err := c.DoRequest("POST", "/api/v1/bundles", req)
	if err != nil {
		return nil, err
	}

	var bundle types.Bundle
	if err := json.Unmarshal(data, &bundle); err != nil {
		return nil, fmt.Errorf("failed to parse bundle response: %w", err)
	}

	return &bundle, nil
}

// UpdateBundle changes bundle metadata; the API answers only a message.
func (c *Client) UpdateBundle(id string, req *types.UpdateBundleRequest) (*types.Acknowledgment, error) {
	data, err := c.DoRequest("PUT", fmt.Sprintf("/api/v1/bundles/%s", id), req)
	if err != nil {
		return nil, err
	}

	var ack types.Acknowledgment
	if err := json.Unmarshal(data, &ack); err != nil {
		return nil, fmt.Errorf("failed to parse bundle update response: %w", err)
	}

	return &ack, nil
}

func (c *Client) DeleteBundle(id string) error {
	_, err := c.DoRequest("DELETE", fmt.Sprintf("/api/v1/bundles/%s", id), nil)
	return err
}

// CRUD operations for Worker Pools

func (c *Client) CreateWorkerPool(req *types.CreateWorkerPoolRequest) (*types.WorkerPoolCreated, error) {
	data, err := c.DoRequest("POST", "/api/v1/worker-pools", req)
	if err != nil {
		return nil, err
	}

	var created types.WorkerPoolCreated
	if err := json.Unmarshal(data, &created); err != nil {
		return nil, fmt.Errorf("failed to parse worker pool response: %w", err)
	}

	return &created, nil
}

func (c *Client) UpdateWorkerPool(id string, req *types.UpdateWorkerPoolRequest) (*types.WorkerPool, error) {
	data, err := c.DoRequest("PATCH", fmt.Sprintf("/api/v1/worker-pools/%s", id), req)
	if err != nil {
		return nil, err
	}

	var pool types.WorkerPool
	if err := json.Unmarshal(data, &pool); err != nil {
		return nil, fmt.Errorf("failed to parse worker pool response: %w", err)
	}

	return &pool, nil
}

func (c *Client) DeleteWorkerPool(id string) error {
	_, err := c.DoRequest("DELETE", fmt.Sprintf("/api/v1/worker-pools/%s", id), nil)
	return err
}

// Run Management

func (c *Client) CreateRun(req *types.CreateRunRequest) (*types.RunCreated, error) {
	data, err := c.DoRequest("POST", "/api/v1/runs", req)
	if err != nil {
		return nil, err
	}

	var run types.RunCreated
	if err := json.Unmarshal(data, &run); err != nil {
		return nil, fmt.Errorf("failed to parse run response: %w", err)
	}

	return &run, nil
}

func (c *Client) ApproveRun(id string) (*types.RunApproval, error) {
	data, err := c.DoRequest("POST", fmt.Sprintf("/api/v1/runs/%s/approve", id), nil)
	if err != nil {
		return nil, err
	}

	var run types.RunApproval
	if err := json.Unmarshal(data, &run); err != nil {
		return nil, fmt.Errorf("failed to parse run response: %w", err)
	}

	return &run, nil
}

func (c *Client) CancelRun(id string) (*types.RunCancel, error) {
	data, err := c.DoRequest("POST", fmt.Sprintf("/api/v1/runs/%s/cancel", id), nil)
	if err != nil {
		return nil, err
	}

	var run types.RunCancel
	if err := json.Unmarshal(data, &run); err != nil {
		return nil, fmt.Errorf("failed to parse run response: %w", err)
	}

	return &run, nil
}

func (c *Client) GetRunLogs(id string) (string, error) {
	data, err := c.DoRequest("GET", fmt.Sprintf("/api/v1/runs/%s/logs", id), nil)
	if err != nil {
		return "", err
	}

	return string(data), nil
}
