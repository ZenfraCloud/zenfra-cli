package cmd

import (
	"encoding/json"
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
