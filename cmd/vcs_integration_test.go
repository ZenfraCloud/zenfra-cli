package cmd

import (
	"strings"
	"testing"
)

func TestVCSIntegrationListRepositories(t *testing.T) {
	api := writeAPI(t, fixture(t, "vcs_repositories_list.json"))
	stdout, _, err := runCLI(t, "vcs-integration", "list-repositories", "65f0c0ffee0000000000a101")
	if err != nil {
		t.Fatal(err)
	}
	reqs := api.Requests()
	if len(reqs) != 1 || reqs[0].Method != "GET" || reqs[0].Path != "/api/v1/vcs/integrations/65f0c0ffee0000000000a101/repos" {
		t.Errorf("requests = %+v, want one GET of the repositories", reqs)
	}
	if !strings.Contains(stdout, "65f0c0ffee0000000000a201") || !strings.Contains(stdout, "platform/network") {
		t.Errorf("stdout:\n%s", stdout)
	}
}

func TestVCSIntegrationListRepositoriesNeedsID(t *testing.T) {
	api := writeAPI(t, fixture(t, "vcs_repositories_list.json"))
	_, _, err := runCLI(t, "vcs-integration", "list-repositories")
	noRequest(t, api, err, "accepts 1 arg(s)")
}
