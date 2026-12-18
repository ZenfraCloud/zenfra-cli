package cmd

import "testing"

func TestSpaceCreate(t *testing.T) {
	api := writeAPI(t, fixture(t, "space.json"))
	if _, _, err := runCLI(t, "space", "create", "--name", "Production", "--slug", "production", "--parent-id", "p1"); err != nil {
		t.Fatal(err)
	}
	oneRequest(t, api, "POST", "/api/v1/spaces", map[string]any{"name": "Production", "slug": "production", "parent_id": "p1"})
}

func TestSpaceCreateNeedsSlug(t *testing.T) {
	api := writeAPI(t, fixture(t, "space.json"))
	_, _, err := runCLI(t, "space", "create", "--name", "Production", "--parent-id", "p1")
	noRequest(t, api, err, `"slug"`)
}

// The API refuses a space without a parent.
func TestSpaceCreateNeedsParent(t *testing.T) {
	cases := map[string][]string{"missing": nil, "blank": {"--parent-id", " "}}
	for name, extra := range cases {
		t.Run(name, func(t *testing.T) {
			api := writeAPI(t, fixture(t, "space.json"))
			_, _, err := runCLI(t, append([]string{"space", "create", "--name", "Production", "--slug", "production"}, extra...)...)
			noRequest(t, api, err, "parent-id")
		})
	}
}

func TestSpaceUpdate(t *testing.T) {
	cases := []struct {
		name string
		args []string
		body map[string]any
	}{
		{"empty description", []string{"--description", ""}, map[string]any{"description": ""}},
		{"name only", []string{"--name", "Prod"}, map[string]any{"name": "Prod"}},
		{"both", []string{"--name", "Prod", "-d", "x"}, map[string]any{"name": "Prod", "description": "x"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			api := writeAPI(t, fixture(t, "space.json"))
			if _, _, err := runCLI(t, append([]string{"space", "update", "c1"}, c.args...)...); err != nil {
				t.Fatal(err)
			}
			oneRequest(t, api, "PUT", "/api/v1/spaces/c1", c.body)
		})
	}
}

func TestSpaceUpdateNeedsAField(t *testing.T) {
	api := writeAPI(t, fixture(t, "space.json"))
	_, _, err := runCLI(t, "space", "update", "c1")
	noRequest(t, api, err, "--name or --description")
}
