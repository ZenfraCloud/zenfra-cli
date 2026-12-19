// Unit tests for output formatting functionality.
// Tests table, JSON, and YAML output formats.

package formatters

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ZenfraCloud/zenfra-cli/pkg/types"
	"github.com/spf13/viper"
)

func captureOutput(f func()) string {
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	f()

	_ = w.Close()
	os.Stdout = old

	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	return buf.String()
}

func TestPrintOutputJSON(t *testing.T) {
	viper.Set("output", "json")
	defer viper.Reset()

	testData := map[string]string{"test": "value"}

	output := captureOutput(func() {
		err := PrintOutput(testData)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
	})

	if !strings.Contains(output, `"test": "value"`) {
		t.Errorf("Expected JSON output to contain test data, got: %s", output)
	}
}

func TestPrintOutputYAML(t *testing.T) {
	viper.Set("output", "yaml")
	defer viper.Reset()

	testData := map[string]string{"test": "value"}

	output := captureOutput(func() {
		err := PrintOutput(testData)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
	})

	if !strings.Contains(output, "test: value") {
		t.Errorf("Expected YAML output to contain test data, got: %s", output)
	}
}

func TestPrintOutputTable(t *testing.T) {
	viper.Set("output", "table")
	defer viper.Reset()

	testTime := time.Now()
	spaces := []types.Space{
		{
			ID:          "space-1",
			Name:        "Test Space",
			Description: "A test space",
			CreatedAt:   testTime,
		},
	}

	output := captureOutput(func() {
		err := PrintOutput(spaces)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
	})

	if !strings.Contains(output, "space-1") {
		t.Errorf("Expected table output to contain space ID, got: %s", output)
	}
	if !strings.Contains(output, "Test Space") {
		t.Errorf("Expected table output to contain space name, got: %s", output)
	}
}

func TestPrintOutputUnsupportedFormat(t *testing.T) {
	viper.Set("output", "invalid")
	defer viper.Reset()

	testData := map[string]string{"test": "value"}

	err := PrintOutput(testData)
	if err == nil {
		t.Error("Expected error for unsupported format")
	}

	expectedMsg := "unsupported output format: invalid"
	if err.Error() != expectedMsg {
		t.Errorf("Expected error message %s, got %s", expectedMsg, err.Error())
	}
}

func TestPrintTableUnsupportedType(t *testing.T) {
	viper.Set("output", "table")
	defer viper.Reset()

	testData := "unsupported type"

	err := PrintOutput(testData)
	if err == nil {
		t.Error("Expected error for unsupported data type")
	}

	expectedMsg := "unsupported data type for table output"
	if err.Error() != expectedMsg {
		t.Errorf("Expected error message %s, got %s", expectedMsg, err.Error())
	}
}

func TestPrintOrganizationDetails(t *testing.T) {
	viper.Set("output", "table")
	defer viper.Reset()

	org := &types.Organization{
		ID:        "org-1",
		Name:      "Test Org",
		Slug:      "test-org",
		Billing:   &types.OrganizationBilling{Plan: "growth"},
		CreatedAt: time.Date(2026, 1, 15, 9, 30, 0, 0, time.UTC),
	}

	output := captureOutput(func() {
		if err := PrintOutput(org); err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
	})

	for _, want := range []string{"org-1", "Test Org", "Slug: test-org", "Plan: growth", "2026-01-15 09:30:00"} {
		if !strings.Contains(output, want) {
			t.Errorf("output does not contain %q: %s", want, output)
		}
	}
}

func TestPrintUserDetails(t *testing.T) {
	viper.Set("output", "table")
	defer viper.Reset()

	withOrg := &types.User{ID: "u1", Email: "dev@example.test", Name: "Dev", Role: "admin",
		OrganizationID: "org-id-1", Organization: &types.UserOrganization{ID: "org-id-1", Name: "Example Org"}}
	out := captureOutput(func() {
		if err := PrintOutput(withOrg); err != nil {
			t.Error(err)
		}
	})
	if !strings.Contains(out, "Organization: Example Org") || !strings.Contains(out, "dev@example.test") {
		t.Errorf("output = %q, want email and organization name", out)
	}

	noOrg := &types.User{ID: "u1", Email: "dev@example.test", OrganizationID: "org-id-1"}
	out = captureOutput(func() {
		if err := PrintOutput(noOrg); err != nil {
			t.Error(err)
		}
	})
	if !strings.Contains(out, "Organization: org-id-1") {
		t.Errorf("output = %q, want the organization_id when the name is missing", out)
	}
}

// YAML keys are the API's JSON names, not yaml.v3's lowercased Go field names.
func TestPrintOutputYAMLUsesJSONNames(t *testing.T) {
	viper.Set("output", "yaml")
	defer viper.Reset()

	data, err := os.ReadFile("../apiclient/testdata/organization_current.json")
	if err != nil {
		t.Fatal(err)
	}
	var org types.Organization
	if err := json.Unmarshal(data, &org); err != nil {
		t.Fatal(err)
	}
	org.Name = "60" // a string that looks like a number stays a string

	output := captureOutput(func() {
		if err := PrintOutput(&org); err != nil {
			t.Error(err)
		}
	})
	for _, want := range []string{"created_at:", "required_approvals: 2", "max: null", "slot_limit: 10", `name: "60"`} {
		if !strings.Contains(output, want) {
			t.Errorf("YAML does not contain %q:\n%s", want, output)
		}
	}
	if strings.Contains(output, "createdat") {
		t.Errorf("YAML uses Go field names:\n%s", output)
	}
}

// loadFixture decodes an API response fixture of internal/apiclient.
func loadFixture(t *testing.T, name string, v any) {
	t.Helper()
	data, err := os.ReadFile("../apiclient/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatal(err)
	}
}

// Each read type prints in table mode, single and as a list, from a real API shape.
func TestPrintReadTypesTable(t *testing.T) {
	viper.Set("output", "table")
	defer viper.Reset()

	var space types.Space
	var stack types.Stack
	var bundle types.Bundle
	var run types.Run
	var pool types.WorkerPool
	loadFixture(t, "space.json", &space)
	loadFixture(t, "stack.json", &stack)
	loadFixture(t, "bundle.json", &bundle)
	loadFixture(t, "run.json", &run)
	loadFixture(t, "worker_pool.json", &pool)

	cases := []struct {
		name         string
		single, list any
		want         []string
	}{
		{"space", &space, []types.Space{space}, []string{"65f0c0ffee0000000000c001", "Production", "production"}},
		{"stack", &stack, []types.Stack{stack}, []string{"network", "opentofu 1.8.0", "https://git.example.test/infra.git"}},
		{"bundle", &bundle, []types.Bundle{bundle}, []string{"aws-credentials", "Shared AWS settings"}},
		{"run", &run, []types.Run{run}, []string{"TRACKED", "AWAITING_APPROVAL", "2026-12-10 12:00:00"}},
		{"worker pool", &pool, []types.WorkerPool{pool}, []string{"private-eu", "PRIVATE"}},
	}
	for _, c := range cases {
		for _, data := range []any{c.single, c.list} {
			output := captureOutput(func() {
				if err := PrintOutput(data); err != nil {
					t.Errorf("%s %T: %v", c.name, data, err)
				}
			})
			for _, w := range c.want {
				if !strings.Contains(output, w) {
					t.Errorf("%s %T: output does not contain %q:\n%s", c.name, data, w, output)
				}
			}
		}
	}
}

// The table library splits a mixed-case header such as "IaC" into "IA C".
func TestPrintStacksTableEngineHeader(t *testing.T) {
	viper.Set("output", "table")
	defer viper.Reset()
	var stack types.Stack
	loadFixture(t, "stack.json", &stack)
	output := captureOutput(func() { _ = PrintOutput([]types.Stack{stack}) })
	header := strings.Split(output, "\n")[1]
	if !strings.Contains(header, " ENGINE ") || strings.Contains(header, "IA C") {
		t.Errorf("stack list header = %q, want an ENGINE column", header)
	}
}

// The create and update answers have the pool ID but no pool name.
func TestPrintStackDetailsWorkerPool(t *testing.T) {
	viper.Set("output", "table")
	defer viper.Reset()
	cases := []struct{ name, json, want string }{
		{"name and ID", `{"worker_pool_id":"e1","worker_pool_name":"private-eu"}`, "Worker Pool: private-eu (e1)\n"},
		{"ID only", `{"worker_pool_id":"e1"}`, "Worker Pool: e1\n"},
		{"no pool", `{}`, "Worker Pool: \n"},
	}
	for _, c := range cases {
		var stack types.Stack
		if err := json.Unmarshal([]byte(c.json), &stack); err != nil {
			t.Fatal(err)
		}
		output := captureOutput(func() { _ = PrintOutput(&stack) })
		if !strings.Contains(output, "\n"+c.want) {
			t.Errorf("%s: output does not contain %q:\n%s", c.name, c.want, output)
		}
	}
}

func TestPrintStackBundlesTable(t *testing.T) {
	viper.Set("output", "table")
	defer viper.Reset()

	data, err := os.ReadFile("../apiclient/testdata/stack_bundles_list.json")
	if err != nil {
		t.Fatal(err)
	}
	var wrapper struct {
		Attachments  []types.StackBundle `json:"attachments"`
		AutoAttached []types.StackBundle `json:"auto_attached"`
	}
	if err := json.Unmarshal(data, &wrapper); err != nil {
		t.Fatal(err)
	}
	rows := append(wrapper.Attachments, wrapper.AutoAttached...)

	output := captureOutput(func() {
		if err := PrintOutput(rows); err != nil {
			t.Error(err)
		}
	})
	for _, want := range []string{"SOURCE", "explicit", "auto", "team-defaults", "65f0c0ffee0000000000aa03"} {
		if !strings.Contains(output, want) {
			t.Errorf("output does not contain %q:\n%s", want, output)
		}
	}
}

// An absent priority (auto row) is an empty cell; priority 0 prints 0.
func TestPriorityCell(t *testing.T) {
	zero, ten := 0, 10
	if got := priorityCell(nil); got != "" {
		t.Errorf("priorityCell(nil) = %q, want empty", got)
	}
	if got := priorityCell(&zero); got != "0" {
		t.Errorf("priorityCell(0) = %q, want 0", got)
	}
	if got := priorityCell(&ten); got != "10" {
		t.Errorf("priorityCell(10) = %q, want 10", got)
	}
}

func TestCheckOutputFormat(t *testing.T) {
	defer viper.Reset()
	for _, f := range []string{"table", "json", "yaml"} {
		viper.Set("output", f)
		if err := CheckOutputFormat(); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	for _, f := range []string{"typo", "JSON", ""} {
		viper.Set("output", f)
		if err := CheckOutputFormat(); err == nil {
			t.Errorf("%q: want an error", f)
		}
	}
}

// A vcs source shows the provider and the repository ID (the stack has no
// repository name), its integration, branch and path.
// The answer of a source update has no stack ID or name: the table shows the
// source and the triggers, -o json the answer as it came.
func TestPrintStackSourceUpdate(t *testing.T) {
	viper.Set("output", "table")
	defer viper.Reset()
	var updated types.StackSourceUpdate
	loadFixture(t, "stack_source_update.json", &updated)

	detail := captureOutput(func() {
		if err := PrintOutput(&updated); err != nil {
			t.Error(err)
		}
	})
	for _, want := range []string{
		"Source: gitlab 65f0c0ffee0000000000a201\n",
		"Integration ID: 65f0c0ffee0000000000a101\n",
		"Repository ID: 65f0c0ffee0000000000a201\n",
		"Branch: release\n",
		"Path: infra\n",
		"Runs on Push: true\n",
		"Pull Request Plans: false\n",
	} {
		if !strings.Contains(detail, want) {
			t.Errorf("source update does not contain %q:\n%s", want, detail)
		}
	}
	if strings.Contains(detail, "Name:") || strings.Contains(detail, "ID: \n") {
		t.Errorf("source update prints stack fields it does not have:\n%s", detail)
	}

	viper.Set("output", "json")
	out := captureOutput(func() {
		if err := PrintOutput(&updated); err != nil {
			t.Error(err)
		}
	})
	data, err := os.ReadFile("../apiclient/testdata/stack_source_update.json")
	if err != nil {
		t.Fatal(err)
	}
	var want, got any
	_ = json.Unmarshal(data, &want)
	if err := json.Unmarshal([]byte(out), &got); err != nil || !reflect.DeepEqual(want, got) {
		t.Errorf("-o json = %s, want the API answer", out)
	}
}

func TestPrintStackVCSSource(t *testing.T) {
	viper.Set("output", "table")
	defer viper.Reset()
	var stack types.Stack
	loadFixture(t, "stack_vcs.json", &stack)

	detail := captureOutput(func() {
		if err := PrintOutput(&stack); err != nil {
			t.Error(err)
		}
	})
	for _, want := range []string{
		"Source: gitlab 65f0c0ffee0000000000a201\n",
		"Integration ID: 65f0c0ffee0000000000a101\n",
		"Repository ID: 65f0c0ffee0000000000a201\n",
		"Branch: release\n",
		"Path: infra\n",
	} {
		if !strings.Contains(detail, want) {
			t.Errorf("stack get does not contain %q:\n%s", want, detail)
		}
	}

	list := captureOutput(func() {
		if err := PrintOutput([]types.Stack{stack}); err != nil {
			t.Error(err)
		}
	})
	if !strings.Contains(list, "gitlab 65f0c0ffee0000000000a201") {
		t.Errorf("stack list does not show the vcs source:\n%s", list)
	}
}

// A raw git source keeps its lines and has no vcs lines.
func TestPrintStackRawGitSource(t *testing.T) {
	viper.Set("output", "table")
	defer viper.Reset()
	var stack types.Stack
	loadFixture(t, "stack.json", &stack)
	detail := captureOutput(func() {
		if err := PrintOutput(&stack); err != nil {
			t.Error(err)
		}
	})
	for _, want := range []string{"Source: https://git.example.test/infra.git\n", "Branch: main\n", "Path: network\n"} {
		if !strings.Contains(detail, want) {
			t.Errorf("stack get does not contain %q:\n%s", want, detail)
		}
	}
	if strings.Contains(detail, "Repository ID") {
		t.Errorf("a raw git stack shows a vcs line:\n%s", detail)
	}
}

// Each repository row shows the ID a vcs source needs, the name to find it by,
// the provider and whether a stack can use it.
func TestPrintVCSRepositoriesTable(t *testing.T) {
	viper.Set("output", "table")
	defer viper.Reset()
	var list struct {
		Repositories []types.VCSRepository `json:"repositories"`
	}
	loadFixture(t, "vcs_repositories_list.json", &list)
	output := captureOutput(func() {
		if err := PrintOutput(list.Repositories); err != nil {
			t.Error(err)
		}
	})
	for _, want := range []string{"FULL NAME", "DEFAULT BRANCH", "65f0c0ffee0000000000a201", "platform/network", "gitlab", "true", "master", "false"} {
		if !strings.Contains(output, want) {
			t.Errorf("output does not contain %q:\n%s", want, output)
		}
	}
}

// The details show the state mode after the IaC line; no block is managed.
func TestPrintStackDetailsStateMode(t *testing.T) {
	viper.Set("output", "table")
	defer viper.Reset()
	for fixture, want := range map[string]string{
		"stack.json":          "\nIaC: opentofu 1.8.0\nState Mode: managed\n",
		"stack_external.json": "\nIaC: opentofu 1.8.0\nState Mode: external\n",
	} {
		var stack types.Stack
		loadFixture(t, fixture, &stack)
		output := captureOutput(func() { _ = PrintOutput(&stack) })
		if !strings.Contains(output, want) {
			t.Errorf("%s: output does not contain %q:\n%s", fixture, want, output)
		}
	}
}

// -o json and -o yaml print the API object: no state_management block is
// added to a legacy answer, and a present one is kept.
func TestPrintStackStateModeJSONYAML(t *testing.T) {
	defer viper.Reset()
	for _, format := range []string{"json", "yaml"} {
		viper.Set("output", format)
		var legacy, external types.Stack
		loadFixture(t, "stack.json", &legacy)
		loadFixture(t, "stack_external.json", &external)
		if out := captureOutput(func() { _ = PrintOutput(&legacy) }); strings.Contains(out, "state_management") {
			t.Errorf("%s: legacy output has state_management:\n%s", format, out)
		}
		out := captureOutput(func() { _ = PrintOutput(&external) })
		want := `"state_management": {
    "mode": "external"
  }`
		if format == "yaml" {
			want = "state_management:\n    mode: external\n"
		}
		if !strings.Contains(out, want) {
			t.Errorf("%s: output does not contain %q:\n%s", format, want, out)
		}
	}
}

// tableCell returns the cell under column of the table row that has a cell
// equal to key; the header line comes first.
func tableCell(t *testing.T, table, key, column string) string {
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
			for i, c := range cells {
				if strings.EqualFold(c, column) {
					col = i
				}
			}
			if col < 0 {
				t.Fatalf("no column %q in:\n%s", column, table)
			}
			continue
		}
		for _, c := range cells {
			if c == key {
				return cells[col]
			}
		}
	}
	t.Fatalf("no row %s in:\n%s", key, table)
	return ""
}

// The list shows what an attach needs: the ID, whether it is active, and the role.
func TestPrintCloudIntegrationsTable(t *testing.T) {
	viper.Set("output", "table")
	defer viper.Reset()
	var list struct {
		Integrations []types.CloudIntegration `json:"integrations"`
	}
	loadFixture(t, "cloud_integrations_list.json", &list)
	var noAWS types.CloudIntegration
	if err := json.Unmarshal([]byte(`{"id":"65f0c0ffee0000000000ca09","name":"no-aws","status":"error"}`), &noAWS); err != nil {
		t.Fatal(err)
	}
	output := captureOutput(func() {
		if err := PrintOutput(append(list.Integrations, noAWS)); err != nil {
			t.Error(err)
		}
	})
	want := map[string]map[string]string{
		"65f0c0ffee0000000000ca01": {"Name": "aws-production", "Space ID": "65f0c0ffee0000000000c001", "Status": "active",
			"Role ARN": "arn:aws:iam::123456789012:role/example"},
		"65f0c0ffee0000000000ca02": {"Name": "aws-legacy", "Space ID": "65f0c0ffee0000000000c000", "Status": "disabled",
			"Role ARN": "arn:aws:iam::123456789012:role/example"},
		"65f0c0ffee0000000000ca09": {"Name": "no-aws", "Space ID": "", "Status": "error", "Role ARN": ""},
	}
	for id, cols := range want {
		for col, v := range cols {
			if got := tableCell(t, output, id, col); got != v {
				t.Errorf("%s %s = %q, want %q", id, col, got, v)
			}
		}
	}
}

// Read and Write come from the read and write booleans, not from permission:
// a write-only row has permission "write" and Read false. An absent boolean
// is an empty cell, never false.
func TestPrintCloudAttachmentsTable(t *testing.T) {
	viper.Set("output", "table")
	defer viper.Reset()
	var list struct {
		Attachments []types.CloudAttachment `json:"attachments"`
	}
	loadFixture(t, "cloud_attachments_list.json", &list)
	var absent types.CloudAttachment
	if err := json.Unmarshal([]byte(`{"id":"65f0c0ffee0000000000cb09","stack_id":"65f0c0ffee0000000000d009","permission":"write"}`), &absent); err != nil {
		t.Fatal(err)
	}
	output := captureOutput(func() {
		if err := PrintOutput(append(list.Attachments, absent)); err != nil {
			t.Error(err)
		}
	})
	const prefix = "zenfra@65f0c0ffee0000000000b001@65f0c0ffee0000000000ca01@"
	want := map[string]map[string]string{
		"65f0c0ffee0000000000cb01": {"Stack ID": "65f0c0ffee0000000000d001", "Read": "true", "Write": "true",
			"Read External ID": prefix + "network@read", "Write External ID": prefix + "network@write"},
		"65f0c0ffee0000000000cb02": {"Stack ID": "65f0c0ffee0000000000d002", "Read": "true", "Write": "false",
			"Read External ID": prefix + "dns@read", "Write External ID": ""},
		"65f0c0ffee0000000000cb03": {"Stack ID": "65f0c0ffee0000000000d003", "Read": "false", "Write": "true",
			"Read External ID": "", "Write External ID": prefix + "edge@write"},
		"65f0c0ffee0000000000cb09": {"Stack ID": "65f0c0ffee0000000000d009", "Read": "", "Write": "",
			"Read External ID": "", "Write External ID": ""},
	}
	for id, cols := range want {
		for col, v := range cols {
			if got := tableCell(t, output, id, col); got != v {
				t.Errorf("%s %s = %q, want %q", id, col, got, v)
			}
		}
	}
}

// The attach answer prints as detail lines, Read and Write from the booleans.
func TestPrintCloudAttachmentDetails(t *testing.T) {
	viper.Set("output", "table")
	defer viper.Reset()
	var att types.CloudAttachment
	loadFixture(t, "cloud_attachment.json", &att)
	const prefix = "zenfra@65f0c0ffee0000000000b001@65f0c0ffee0000000000ca01@network@"
	want := "Attachment ID: 65f0c0ffee0000000000cb01\n" +
		"Integration ID: 65f0c0ffee0000000000ca01\n" +
		"Stack ID: 65f0c0ffee0000000000d001\n" +
		"Read: true\n" +
		"Write: true\n" +
		"Read External ID: " + prefix + "read\n" +
		"Write External ID: " + prefix + "write\n"
	if got := captureOutput(func() { _ = PrintOutput(&att) }); got != want {
		t.Errorf("output:\n%s\nwant:\n%s", got, want)
	}
}
