//go:build contract

// Contract tests: the built zenfra binary against a local Zenfra API.
// make contract runs them with the ZENFRA_CONTRACT_* values of a fresh seed (README.md).

package contract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// seed holds the values that the harness passes. The variable names are a
// contract with the harness: do not rename them.
var seed struct {
	endpoint, adminToken, adminEmail, approverToken, orgID, spaceID, poolID,
	stackID, autoBundleID, finishedRunID, quorumRunID, parkedRunID,
	vcsProvider, vcsIntegrationID, vcsRepositoryID,
	cloudIntegrationID string
}

// bin is the binary that make contract built with the release flags.
var bin string

// TestMain fails, never skips: a missing value, or an endpoint that is not
// a local API, stops the suite before any CLI call.
func TestMain(m *testing.M) {
	values := map[string]*string{
		"ZENFRA_CLI_BIN":                  &bin,
		"ZENFRA_CONTRACT_ENDPOINT":        &seed.endpoint,
		"ZENFRA_CONTRACT_ADMIN_TOKEN":     &seed.adminToken,
		"ZENFRA_CONTRACT_ADMIN_EMAIL":     &seed.adminEmail,
		"ZENFRA_CONTRACT_APPROVER_TOKEN":  &seed.approverToken,
		"ZENFRA_CONTRACT_ORG_ID":          &seed.orgID,
		"ZENFRA_CONTRACT_SPACE_ID":        &seed.spaceID,
		"ZENFRA_CONTRACT_WORKER_POOL_ID":  &seed.poolID,
		"ZENFRA_CONTRACT_STACK_ID":        &seed.stackID,
		"ZENFRA_CONTRACT_AUTO_BUNDLE_ID":  &seed.autoBundleID,
		"ZENFRA_CONTRACT_FINISHED_RUN_ID": &seed.finishedRunID,
		"ZENFRA_CONTRACT_QUORUM_RUN_ID":   &seed.quorumRunID,
		"ZENFRA_CONTRACT_PARKED_RUN_ID":   &seed.parkedRunID,

		"ZENFRA_CONTRACT_VCS_PROVIDER":       &seed.vcsProvider,
		"ZENFRA_CONTRACT_VCS_INTEGRATION_ID": &seed.vcsIntegrationID,
		"ZENFRA_CONTRACT_VCS_REPOSITORY_ID":  &seed.vcsRepositoryID,

		"ZENFRA_CONTRACT_CLOUD_INTEGRATION_ID": &seed.cloudIntegrationID,
	}
	var missing []string
	for name, value := range values {
		*value = os.Getenv(name)
		if *value == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		stop("missing or empty: %s. See contract/README.md.",
			strings.Join(missing, ", "))
	}
	if !loopbackHTTP(seed.endpoint) {
		stop("ZENFRA_CONTRACT_ENDPOINT must be http on a loopback host: these tests create, change and delete data.")
	}
	os.Exit(m.Run())
}

func stop(format string, a ...any) {
	_, _ = fmt.Fprintf(os.Stderr, "contract: "+format+"\n", a...)
	os.Exit(1)
}

func loopbackHTTP(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "http" {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return strings.EqualFold(u.Hostname(), "localhost") || (ip != nil && ip.IsLoopback())
}

// keyPattern matches user API keys (zenfra_...) and worker pool keys (wp_<id>.<secret>).
var keyPattern = regexp.MustCompile(`zenfra_[A-Za-z0-9_-]+|wp_[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)

// redact removes each key from text for a test message: the harness copies
// each output event of this suite into its CI log.
func redact(s string) string {
	for _, key := range []string{seed.adminToken, seed.approverToken} {
		if key != "" {
			s = strings.ReplaceAll(s, key, "[key]")
		}
	}
	return keyPattern.ReplaceAllString(s, "[key]")
}

// errorf and fatalf are the only way a test message is written: they redact
// the whole message, whatever value in it holds a key.
func errorf(t testing.TB, format string, a ...any) {
	t.Helper()
	t.Error(redact(fmt.Sprintf(format, a...)))
}

func fatalf(t testing.TB, format string, a ...any) {
	t.Helper()
	t.Fatal(redact(fmt.Sprintf(format, a...)))
}

// cli runs the binary for one scenario. The environment of each call is built
// from nothing: the scenario's own HOME, the seeded endpoint and, unless token
// is empty (stored credentials), a seeded key. Nothing comes from the shell.
type cli struct {
	t     testing.TB
	home  string
	token string
}

func newCLI(t testing.TB) *cli { return &cli{t: t, home: t.TempDir(), token: seed.adminToken} }

// as returns a runner on the same HOME that sends another key ("" = the stored credentials).
func (c *cli) as(token string) *cli {
	d := *c
	d.token = token
	return &d
}

func (c *cli) exec(args ...string) (stdout, stderr string, err error) {
	cmd := exec.Command(bin, args...) // #nosec G204 -- the binary that make contract built
	cmd.Env = []string{"HOME=" + c.home, "ZENFRA_API_ENDPOINT=" + seed.endpoint}
	if c.token != "" {
		cmd.Env = append(cmd.Env, "ZENFRA_API_TOKEN="+c.token)
	}
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	return out.String(), errOut.String(), err
}

// ok runs a command that must succeed.
func (c *cli) ok(args ...string) (stdout, stderr string) {
	c.t.Helper()
	stdout, stderr, err := c.exec(args...)
	if err != nil {
		fatalf(c.t, "zenfra %s: %v\nstdout: %s\nstderr: %s", strings.Join(args, " "), err, stdout, stderr)
	}
	return stdout, stderr
}

// fails runs a command that must fail and returns its stderr.
func (c *cli) fails(args ...string) string {
	c.t.Helper()
	stdout, stderr, err := c.exec(args...)
	if err == nil {
		fatalf(c.t, "zenfra %s succeeded, want an error\nstdout: %s", strings.Join(args, " "), stdout)
	}
	return stderr
}

// jsonObj runs a command with -o json that must succeed and decodes the object it prints.
func (c *cli) jsonObj(args ...string) map[string]any {
	c.t.Helper()
	stdout, _ := c.ok(append(slices.Clone(args), "-o", "json")...)
	var obj map[string]any
	if err := json.Unmarshal([]byte(stdout), &obj); err != nil {
		fatalf(c.t, "zenfra %s -o json: %v\nstdout: %s", strings.Join(args, " "), err, stdout)
	}
	return obj
}

// str returns the non-empty string at key of a decoded object.
func str(t testing.TB, obj map[string]any, key string) string {
	t.Helper()
	s, _ := obj[key].(string)
	if s == "" {
		fatalf(t, "%q is missing or empty in %s", key, fmt.Sprint(obj))
	}
	return s
}

// field returns the value of a "Key: value" line of a detail view.
func field(t testing.TB, out, key string) string {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(line, key+":"); ok {
			return strings.TrimSpace(v)
		}
	}
	fatalf(t, "no %q line in:\n%s", key, out)
	return ""
}

// cell returns the cell under column of the table row that has a cell equal to key.
func cell(t testing.TB, table, key, column string) string {
	t.Helper()
	col := -1
	for _, line := range strings.Split(table, "\n") {
		cells := strings.Split(line, "│")
		if len(cells) < 3 {
			continue // a border line
		}
		cells = cells[1 : len(cells)-1]
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		if col < 0 {
			col = slices.IndexFunc(cells, func(c string) bool { return strings.EqualFold(c, column) })
			continue // the header line comes first
		}
		if slices.Contains(cells, key) {
			return cells[col]
		}
	}
	fatalf(t, "no row %s with a column %q in:\n%s", key, column, table)
	return ""
}

func equal[T comparable](t testing.TB, what string, got, want T) {
	t.Helper()
	if got != want {
		errorf(t, "%s = %v, want %v", what, got, want)
	}
}

func contains(t testing.TB, what, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		errorf(t, "%s = %q, want it to contain %q", what, got, want)
	}
}

// unique makes names and slugs that no other run of this suite uses.
var unique = strconv.FormatInt(time.Now().UnixNano(), 36)

const (
	gitURL    = "https://github.com/ZenfraCloud/zenfra-tf-min-stack-public"
	tfVersion = "1.14.2"
)

// recorder keeps the messages of the helpers; Fatal does not stop the test.
type recorder struct {
	testing.TB
	msgs []string
}

func (r *recorder) Helper()           {}
func (r *recorder) Error(args ...any) { r.msgs = append(r.msgs, fmt.Sprint(args...)) }
func (r *recorder) Fatal(args ...any) { r.Error(args...) }

// Each failure path of the helpers, with keys in each value it prints.
func TestMessagesRedactKeys(t *testing.T) {
	user := "zenfra_" + strings.Repeat("Ab1-_", 9)
	pool := "wp_65f0c0ffee0000000000a001.Qk-_x9" + strings.Repeat("z", 37)
	keys := []string{user, pool, seed.adminToken, seed.approverToken}
	rec := &recorder{TB: t}
	c := newCLI(t)
	c.t = rec
	table := "│ ID │ TYPE │\n│ " + pool + " │ " + user + " │\n"

	equal(rec, "Type", user, pool)
	equal(rec, "transitioned", any(seed.adminToken), any(seed.approverToken))
	contains(rec, "stderr", pool, user)
	str(rec, map[string]any{"id": "", "x": user}, "id")
	field(rec, "Name: "+pool+"\n", user)
	cell(rec, table, user, "Source")
	cell(rec, table, seed.approverToken, "Type")
	c.ok(seed.adminToken)                     // cobra: unknown command "<key>"
	c.fails("help", seed.approverToken, pool) // exits 0 and prints the keys as unknown topics
	if len(rec.msgs) != 9 {
		fatalf(t, "%d messages, want 9: a failure path did not report", len(rec.msgs))
	}
	for i, msg := range rec.msgs {
		for _, key := range keys {
			if strings.Contains(msg, key) {
				errorf(t, "message %d shows a key of %d characters", i, len(key))
			}
		}
	}
}

// One HOME, no ZENFRA_API_TOKEN: login, the stored credentials, config and logout.
func TestLoginStoredCredentials(t *testing.T) {
	c := newCLI(t).as("")
	_, stderr := c.ok("login", "--token", seed.adminToken)
	contains(t, "login banner", stderr, seed.adminEmail)
	creds := filepath.Join(c.home, ".zenfra", "credentials")
	info, err := os.Stat(creds)
	if err != nil {
		fatalf(t, "credentials file: %v", err)
	}
	equal(t, "credentials file mode", info.Mode().Perm(), os.FileMode(0o600))

	out, _ := c.ok("whoami")
	equal(t, "whoami Email", field(t, out, "Email"), seed.adminEmail)

	// ZENFRA_API_ENDPOINT overrides the file, so the file itself is read.
	c.ok("config", "set", "api_url", seed.endpoint)
	file, err := os.ReadFile(filepath.Join(c.home, ".zenfra", "config.yaml"))
	if err != nil {
		fatalf(t, "config file: %v", err)
	}
	contains(t, "config file", string(file), seed.endpoint)
	out, _ = c.ok("config", "get", "api_url")
	equal(t, "config get api_url", strings.TrimSpace(out), seed.endpoint)

	equal(t, "organization current id", str(t, c.jsonObj("organization", "current"), "id"), seed.orgID)

	c.ok("logout")
	if _, err := os.Stat(creds); !os.IsNotExist(err) {
		errorf(t, "credentials file after logout: %v, want it removed", err)
	}
	contains(t, "whoami after logout", c.fails("whoami"), "zenfra login")
}

// Reads run in table mode: -o json of a read type only repeats the API
// object, the table shows the fields the CLI decoded.
func TestSpaceReads(t *testing.T) {
	c := newCLI(t)
	out, _ := c.ok("space", "list")
	if cell(t, out, seed.spaceID, "Slug") == "" {
		errorf(t, "space list: the seeded space has no slug")
	}
	out, _ = c.ok("space", "get", seed.spaceID)
	equal(t, "space get ID", field(t, out, "ID"), seed.spaceID)
	if field(t, out, "Parent ID") == "" {
		errorf(t, "space get: the seeded space has no parent")
	}
}

func TestStackReads(t *testing.T) {
	c := newCLI(t)
	out, _ := c.ok("stack", "list", "--space-id", seed.spaceID)
	equal(t, "stack list Space ID", cell(t, out, seed.stackID, "Space ID"), seed.spaceID)
	out, _ = c.ok("stack", "get", seed.stackID)
	equal(t, "stack get Space ID", field(t, out, "Space ID"), seed.spaceID)
	contains(t, "stack get Worker Pool", field(t, out, "Worker Pool"), seed.poolID)
	out, _ = c.ok("stack", "list-bundles", seed.stackID)
	equal(t, "stack list-bundles Source", cell(t, out, seed.autoBundleID, "Source"), "auto")
}

func TestBundleReads(t *testing.T) {
	c := newCLI(t)
	out, _ := c.ok("bundle", "list")
	if cell(t, out, seed.autoBundleID, "Slug") == "" {
		errorf(t, "bundle list: the seeded bundle has no slug")
	}
	out, _ = c.ok("bundle", "get", seed.autoBundleID)
	equal(t, "bundle get ID", field(t, out, "ID"), seed.autoBundleID)
}

func TestWorkerPoolReads(t *testing.T) {
	c := newCLI(t)
	out, _ := c.ok("worker-pool", "list")
	equal(t, "worker-pool list Type", cell(t, out, seed.poolID, "Type"), "PRIVATE")
	out, _ = c.ok("worker-pool", "get", seed.poolID)
	equal(t, "worker-pool get ID", field(t, out, "ID"), seed.poolID)
	equal(t, "worker-pool get Type", field(t, out, "Type"), "PRIVATE")
}

func TestRunReads(t *testing.T) {
	c := newCLI(t)
	out, _ := c.ok("run", "list", "--stack-id", seed.stackID)
	equal(t, "run list Status", cell(t, out, seed.finishedRunID, "Status"), "FINISHED")
	out, _ = c.ok("run", "get", seed.finishedRunID)
	equal(t, "run get Status", field(t, out, "Status"), "FINISHED")
	equal(t, "run get Stack ID", field(t, out, "Stack ID"), seed.stackID)
	out, _ = c.ok("run", "logs", seed.finishedRunID)
	if strings.TrimSpace(out) == "" {
		errorf(t, "run logs printed nothing")
	}
}

func TestSpaceWrites(t *testing.T) {
	c := newCLI(t)
	name := "cli-space-" + unique
	id := str(t, c.jsonObj("space", "create", "--name", name, "--slug", name, "--parent-id", seed.spaceID), "id")
	out, _ := c.ok("space", "get", id)
	equal(t, "space get Parent ID", field(t, out, "Parent ID"), seed.spaceID)
	out, _ = c.ok("space", "update", id, "--name", name+"-renamed")
	equal(t, "space update Name", field(t, out, "Name"), name+"-renamed")
	c.ok("space", "delete", id, "--yes")
	c.fails("space", "get", id)
}

func TestBundleWrites(t *testing.T) {
	c := newCLI(t)
	name := "cli-bundle-" + unique
	id := str(t, c.jsonObj("bundle", "create", "--name", name, "--slug", name, "--description", "first"), "id")
	out, _ := c.ok("bundle", "update", id, "--description", "second")
	if strings.TrimSpace(out) == "" {
		errorf(t, "bundle update printed no acknowledgment")
	}
	out, _ = c.ok("bundle", "get", id)
	equal(t, "bundle get Description", field(t, out, "Description"), "second")
	c.ok("bundle", "delete", id, "--yes")
	c.fails("bundle", "get", id)
}

func TestStackWrites(t *testing.T) {
	c := newCLI(t)
	bundle := "cli-attach-" + unique
	bundleID := str(t, c.jsonObj("bundle", "create", "--name", bundle, "--slug", bundle), "id")

	// stateMode is the state_management.mode of stack get -o json.
	stateMode := func(id string) string {
		sm, _ := c.jsonObj("stack", "get", id)["state_management"].(map[string]any)
		return str(t, sm, "mode")
	}

	unassigned := str(t, c.jsonObj("stack", "create", "--state-mode", "managed", "--name", "cli-unassigned-"+unique,
		"--space-id", seed.spaceID, "--engine", "terraform", "--engine-version", tfVersion, "--git-repository", gitURL), "id")
	out, _ := c.ok("stack", "get", unassigned)
	equal(t, "stack create without a pool: Worker Pool", field(t, out, "Worker Pool"), "")
	equal(t, "stack create without a pool: Public Pool Allowed", field(t, out, "Public Pool Allowed"), "false")
	// The API ignores worker_pool_id while the public pool is on: read the stack again.
	c.ok("stack", "update", unassigned, "--worker-pool-id", seed.poolID)
	out, _ = c.ok("stack", "get", unassigned)
	contains(t, "stack update: Worker Pool", field(t, out, "Worker Pool"), seed.poolID)
	equal(t, "stack create managed: State Mode", field(t, out, "State Mode"), "managed")
	equal(t, "stack create managed: state_management.mode", stateMode(unassigned), "managed")

	// pooled never runs, so the external mode needs no backend block in gitURL.
	pooled := str(t, c.jsonObj("stack", "create", "--state-mode", "external", "--name", "cli-pooled-"+unique,
		"--space-id", seed.spaceID, "--engine", "terraform", "--engine-version", tfVersion, "--git-repository", gitURL,
		"--worker-pool-id", seed.poolID), "id")
	out, _ = c.ok("stack", "get", pooled)
	contains(t, "stack create with a pool: Worker Pool", field(t, out, "Worker Pool"), seed.poolID)
	equal(t, "stack create external: State Mode", field(t, out, "State Mode"), "external")
	equal(t, "stack create external: state_management.mode", stateMode(pooled), "external")

	c.ok("stack", "attach-bundle", pooled, "--bundle-id", bundleID)
	out, _ = c.ok("stack", "list-bundles", pooled)
	equal(t, "attached bundle Source", cell(t, out, bundleID, "Source"), "explicit")
	c.ok("stack", "detach-bundle", pooled, "--bundle-id", bundleID)
	// Stack delete removes attachments too, so the detach is checked first.
	out, _ = c.ok("stack", "list-bundles", pooled)
	if strings.Contains(out, bundleID) {
		errorf(t, "stack list-bundles after detach still shows the bundle:\n%s", out)
	}

	c.ok("stack", "delete", unassigned, "--yes")
	c.ok("stack", "delete", pooled, "--yes")
	c.fails("stack", "get", pooled)
	c.ok("bundle", "delete", bundleID, "--yes") // the API refuses to delete an attached bundle
}

// A stack with a vcs source: create, the reads in table mode, a partial
// update to a Git URL that keeps branch and path, and a complete update back.
func TestStackVCSSource(t *testing.T) {
	c := newCLI(t)
	source := seed.vcsProvider + " " + seed.vcsRepositoryID
	id := str(t, c.jsonObj("stack", "create", "--state-mode", "managed", "--name", "cli-vcs-"+unique, "--space-id", seed.spaceID,
		"--engine", "terraform", "--engine-version", tfVersion, "--vcs-provider", seed.vcsProvider,
		"--vcs-integration-id", seed.vcsIntegrationID, "--vcs-repository-id", seed.vcsRepositoryID,
		"--git-path", "infra"), "id")
	out, _ := c.ok("stack", "get", id)
	equal(t, "stack get Source", field(t, out, "Source"), source)
	equal(t, "stack get Integration ID", field(t, out, "Integration ID"), seed.vcsIntegrationID)
	equal(t, "stack get Repository ID", field(t, out, "Repository ID"), seed.vcsRepositoryID)
	equal(t, "stack get Branch", field(t, out, "Branch"), "main")
	equal(t, "stack get Path", field(t, out, "Path"), "infra")
	out, _ = c.ok("stack", "list", "--space-id", seed.spaceID)
	equal(t, "stack list Source", cell(t, out, id, "Source"), source)

	// Partial: the CLI reads the stack and keeps its branch and path.
	c.ok("stack", "update", id, "--git-repository", gitURL)
	out, _ = c.ok("stack", "get", id)
	equal(t, "update to a Git URL: Source", field(t, out, "Source"), gitURL)
	equal(t, "update to a Git URL: Branch", field(t, out, "Branch"), "main")
	equal(t, "update to a Git URL: Path", field(t, out, "Path"), "infra")

	// Complete: no read; --git-path "" is the repository root.
	c.ok("stack", "update", id, "--vcs-provider", seed.vcsProvider, "--vcs-integration-id", seed.vcsIntegrationID,
		"--vcs-repository-id", seed.vcsRepositoryID, "--git-branch", "main", "--git-path", "")
	out, _ = c.ok("stack", "get", id)
	equal(t, "update to vcs: Source", field(t, out, "Source"), source)
	equal(t, "update to vcs: Branch", field(t, out, "Branch"), "main")
	equal(t, "update to vcs: Path", field(t, out, "Path"), "")

	// Key B has the role write. A source-only change takes the source route
	// (Write); a change with --name takes the general update (Admin).
	b := c.as(seed.approverToken)
	out, stderr := b.ok("stack", "update", id, "--git-path", "infra")
	contains(t, "source-only update with a write key", stderr, "Source of stack '"+id+"' updated")
	equal(t, "source-only update with a write key: Path", field(t, out, "Path"), "infra")
	out, _ = c.ok("stack", "get", id)
	equal(t, "after the write key's update: Source", field(t, out, "Source"), source)
	equal(t, "after the write key's update: Path", field(t, out, "Path"), "infra")

	renamed := "cli-vcs-renamed-" + unique
	stderr = b.fails("stack", "update", id, "--name", renamed)
	contains(t, "rename with a write key", stderr, "at least the Admin role")
	stderr = b.fails("stack", "update", id, "--name", renamed, "--git-path", "modules")
	contains(t, "rename and source with a write key", stderr, "at least the Admin role")
	out, _ = c.ok("stack", "get", id)
	equal(t, "after the refusals: Name", field(t, out, "Name"), "cli-vcs-"+unique)
	equal(t, "after the refusals: Path", field(t, out, "Path"), "infra")

	// The same change with the admin key.
	c.ok("stack", "update", id, "--name", renamed, "--git-path", "modules")
	out, _ = c.ok("stack", "get", id)
	equal(t, "rename and source with the admin key: Name", field(t, out, "Name"), renamed)
	equal(t, "rename and source with the admin key: Path", field(t, out, "Path"), "modules")
	equal(t, "rename and source with the admin key: Source", field(t, out, "Source"), source)

	c.ok("stack", "delete", id, "--yes")
	c.fails("stack", "get", id)
}

func TestVCSIntegrationReads(t *testing.T) {
	out, _ := newCLI(t).ok("vcs-integration", "list-repositories", seed.vcsIntegrationID)
	equal(t, "list-repositories Provider", cell(t, out, seed.vcsRepositoryID, "Provider"), seed.vcsProvider)
	equal(t, "list-repositories Enabled", cell(t, out, seed.vcsRepositoryID, "Enabled"), "true")
}

// One scenario for the cloud integration commands and the stack create
// flags: scope, roles, the permission, a duplicate, a refusal before the
// create, and detach.
func TestCloudIntegration(t *testing.T) {
	c := newCLI(t)
	ci := seed.cloudIntegrationID
	out, _ := c.ok("cloud-integration", "list", "--space-id", seed.spaceID)
	equal(t, "cloud-integration list --space-id Status", cell(t, out, ci, "Status"), "active")

	// The integration is in SPACE_ID, so it is in scope for a child space.
	space := "cli-ci-" + unique
	child := str(t, c.jsonObj("space", "create", "--name", space, "--slug", space, "--parent-id", seed.spaceID), "id")
	out, stderr := c.ok("stack", "create", "--state-mode", "managed", "--name", "cli-ci-write-"+unique,
		"--space-id", child, "--engine", "terraform", "--engine-version", tfVersion, "--git-repository", gitURL,
		"--cloud-integration-id", ci, "--cloud-integration-permission", "write")
	s1 := field(t, out, "ID")
	contains(t, "stack create with the integration: stderr", stderr, "Cloud integration "+ci+" attached to stack "+s1)
	out, _ = c.ok("cloud-integration", "list-attachments", ci)
	equal(t, "write attachment: Read", cell(t, out, s1, "Read"), "true")
	equal(t, "write attachment: Write", cell(t, out, s1, "Write"), "true")
	if v := cell(t, out, s1, "Read External ID"); !strings.HasSuffix(v, "@read") {
		errorf(t, "write attachment: Read External ID = %q, want a suffix @read", v)
	}
	if v := cell(t, out, s1, "Write External ID"); !strings.HasSuffix(v, "@write") {
		errorf(t, "write attachment: Write External ID = %q, want a suffix @write", v)
	}

	// Attach needs the Admin role; key B has the role write.
	s2 := str(t, c.jsonObj("stack", "create", "--state-mode", "managed", "--name", "cli-ci-read-"+unique,
		"--space-id", seed.spaceID, "--engine", "terraform", "--engine-version", tfVersion, "--git-repository", gitURL), "id")
	stderr = c.as(seed.approverToken).fails("cloud-integration", "attach", ci, "--stack-id", s2, "--permission", "read")
	contains(t, "attach with a write key", stderr, "at least the Admin role")
	c.ok("cloud-integration", "attach", ci, "--stack-id", s2, "--permission", "read")
	out, _ = c.ok("cloud-integration", "list-attachments", ci)
	equal(t, "read attachment: Read", cell(t, out, s2, "Read"), "true")
	equal(t, "read attachment: Write", cell(t, out, s2, "Write"), "false")
	equal(t, "read attachment: Write External ID", cell(t, out, s2, "Write External ID"), "")
	stderr = c.fails("cloud-integration", "attach", ci, "--stack-id", s2, "--permission", "read")
	contains(t, "attach again", stderr, "already exists")

	// The parent of SPACE_ID (the root space) is out of scope.
	out, _ = c.ok("space", "get", seed.spaceID)
	parent := field(t, out, "Parent ID")
	s3 := str(t, c.jsonObj("stack", "create", "--state-mode", "managed", "--name", "cli-ci-root-"+unique,
		"--space-id", parent, "--engine", "terraform", "--engine-version", tfVersion, "--git-repository", gitURL), "id")
	stderr = c.fails("cloud-integration", "attach", ci, "--stack-id", s3, "--permission", "read")
	contains(t, "attach out of scope", stderr, "API error (404)")
	contains(t, "attach out of scope", stderr, "it is not in the space of the stack or a parent space of it")
	refused := "cli-ci-refused-" + unique
	stderr = c.fails("stack", "create", "--state-mode", "managed", "--name", refused,
		"--space-id", parent, "--engine", "terraform", "--engine-version", tfVersion, "--git-repository", gitURL,
		"--cloud-integration-id", ci, "--cloud-integration-permission", "read")
	contains(t, "stack create out of scope", stderr,
		"cloud integration "+ci+" not found, or not in space "+parent+" or a parent space of it; the stack was not created")
	out, _ = c.ok("stack", "list", "--space-id", parent)
	equal(t, "stack list of the parent: Name of S3", cell(t, out, s3, "Name"), "cli-ci-root-"+unique)
	if strings.Contains(out, refused) {
		errorf(t, "stack list after the refused create has stack %s:\n%s", refused, out)
	}

	_, stderr = c.ok("cloud-integration", "detach", ci, "--stack-id", s2)
	contains(t, "detach", stderr, "Cloud integration "+ci+" detached from stack "+s2)
	out, _ = c.ok("cloud-integration", "list-attachments", ci)
	equal(t, "after the detach of S2: Write of S1", cell(t, out, s1, "Write"), "true")
	if strings.Contains(out, s2) {
		errorf(t, "list-attachments after detach still has stack %s:\n%s", s2, out)
	}
	stderr = c.fails("cloud-integration", "detach", ci, "--stack-id", s2)
	contains(t, "detach again", stderr, "no attachment of integration "+ci+" to stack "+s2)

	for _, id := range []string{s1, s2, s3} {
		c.ok("stack", "delete", id, "--yes")
	}
	c.ok("space", "delete", child, "--yes")
}

func TestWorkerPoolWrites(t *testing.T) {
	c := newCLI(t)
	name := "cli-pool-" + unique
	created := c.jsonObj("worker-pool", "create", "--name", name)
	if key, _ := created["api_key"].(string); key == "" {
		errorf(t, "worker-pool create gave no api_key")
	}
	pool, _ := created["pool"].(map[string]any)
	id := str(t, pool, "id")
	out, _ := c.ok("worker-pool", "update", id, "--name", name+"-renamed", "--active=false")
	equal(t, "worker-pool update Name", field(t, out, "Name"), name+"-renamed")
	equal(t, "worker-pool update Active", field(t, out, "Active"), "false")
	out, _ = c.ok("worker-pool", "get", id)
	equal(t, "worker-pool get Active", field(t, out, "Active"), "false")
	c.ok("worker-pool", "delete", id, "--yes")
	c.fails("worker-pool", "get", id)

	// Key B has the role write; creating a pool needs admin.
	stderr := c.as(seed.approverToken).fails("worker-pool", "create", "--name", name+"-denied")
	contains(t, "worker-pool create with a write key", stderr, "insufficient permissions")
	contains(t, "worker-pool create with a write key", stderr, "at least the Admin role")
}

// A pool without a worker keeps the run QUEUED, so the cancel is immediate.
func TestRunCreateAndCancel(t *testing.T) {
	c := newCLI(t)
	created := c.jsonObj("worker-pool", "create", "--name", "cli-idle-"+unique)
	pool, _ := created["pool"].(map[string]any)
	poolID := str(t, pool, "id")
	stackID := str(t, c.jsonObj("stack", "create", "--state-mode", "managed", "--name", "cli-queued-"+unique, "--space-id", seed.spaceID,
		"--engine", "terraform", "--engine-version", tfVersion, "--git-repository", gitURL,
		"--worker-pool-id", poolID), "id")

	run := c.jsonObj("run", "create", "--stack-id", stackID, "--type", "PROPOSED", "--variable", "CONTRACT_VAR=a,b")
	runID := str(t, run, "run_id")
	equal(t, "run create type", str(t, run, "type"), "PROPOSED")
	cancel := c.jsonObj("run", "cancel", runID, "--yes")
	equal(t, "run cancel run_id", str(t, cancel, "run_id"), runID)
	equal(t, "run cancel action", str(t, cancel, "action"), "cancelled_immediately")
}

// The only test that uses QUORUM_RUN_ID: two approvals, key A then key B.
func TestRunApproveQuorum(t *testing.T) {
	c := newCLI(t)
	first := c.jsonObj("run", "approve", seed.quorumRunID)
	equal(t, "first approval status", str(t, first, "status"), "AWAITING_APPROVAL")
	equal(t, "first approval transitioned", first["transitioned"], any(false))
	equal(t, "first approval approvals_counted", first["approvals_counted"], any(1.0))
	equal(t, "first approval required_approvals", first["required_approvals"], any(2.0))

	second := c.as(seed.approverToken).jsonObj("run", "confirm", seed.quorumRunID)
	equal(t, "second approval transitioned", second["transitioned"], any(true))
	equal(t, "second approval status", str(t, second, "status"), "APPLYING")
}

// The only test that uses PARKED_RUN_ID.
func TestRunCancelWaiting(t *testing.T) {
	cancel := newCLI(t).jsonObj("run", "cancel", seed.parkedRunID, "--yes")
	equal(t, "run cancel run_id", str(t, cancel, "run_id"), seed.parkedRunID)
	equal(t, "run cancel action", str(t, cancel, "action"), "cancelled_immediately")
}

func TestErrors(t *testing.T) {
	c := newCLI(t)
	stderr := c.as("zenfra_" + strings.Repeat("x", 43)).fails("whoami")
	contains(t, "whoami with an unknown key", stderr, "invalid or expired token")
	contains(t, "whoami with an unknown key", stderr, "zenfra login")
	stderr = c.fails("stack", "get", "ffffffffffffffffffffffff")
	contains(t, "stack get of an unknown ID", stderr, "resource not found")
}
