// Package formatters writes CLI output as a table, JSON or YAML.
package formatters

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/ZenfraCloud/zenfra-cli/pkg/types"
	"github.com/olekukonko/tablewriter"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

// CheckOutputFormat refuses an output mode PrintOutput cannot print. Commands
// check it before any request, so a write never succeeds and then fails to
// show its answer (such as a one-time worker pool key).
func CheckOutputFormat() error {
	switch format := viper.GetString("output"); format {
	case "table", "json", "yaml":
		return nil
	default:
		return fmt.Errorf("unsupported output format %q: use table, json or yaml (set by -o or by output in the config file)", format)
	}
}

func PrintOutput(data interface{}) error {
	format := viper.GetString("output")

	switch format {
	case "json":
		return printJSON(data)
	case "yaml":
		return printYAML(data)
	case "table":
		return printTable(data)
	default:
		return fmt.Errorf("unsupported output format: %s", format)
	}
}

func printJSON(data interface{}) error {
	jsonData, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal JSON: %w", err)
	}
	fmt.Println(string(jsonData))
	return nil
}

// printYAML goes through JSON, so the keys are the API's json names and not
// yaml.v3's lowercased Go field names, and the field order stays.
func printYAML(data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to marshal YAML: %w", err)
	}
	var node yaml.Node
	if err := yaml.Unmarshal(jsonData, &node); err != nil {
		return fmt.Errorf("failed to marshal YAML: %w", err)
	}
	blockStyle(&node)
	yamlData, err := yaml.Marshal(&node)
	if err != nil {
		return fmt.Errorf("failed to marshal YAML: %w", err)
	}
	fmt.Print(string(yamlData))
	return nil
}

// blockStyle drops the JSON flow and quote styles; the encoder still quotes a
// string that would read as another type.
func blockStyle(n *yaml.Node) {
	n.Style = 0
	for _, c := range n.Content {
		blockStyle(c)
	}
}

func printTable(data interface{}) error {
	switch v := data.(type) {
	case []types.Space:
		printSpacesTable(v)
	case *types.Space:
		printSpaceDetails(v)
	case []types.Stack:
		printStacksTable(v)
	case *types.Stack:
		printStackDetails(v)
	case *types.StackSourceUpdate:
		printStackSourceUpdate(v)
	case []types.Bundle:
		printBundlesTable(v)
	case *types.Bundle:
		printBundleDetails(v)
	case []types.StackBundle:
		printStackBundlesTable(v)
	case []types.VCSRepository:
		printVCSRepositoriesTable(v)
	case []types.CloudIntegration:
		printCloudIntegrationsTable(v)
	case []types.CloudAttachment:
		printCloudAttachmentsTable(v)
	case *types.CloudAttachment:
		printCloudAttachmentDetails(v)
	case []types.Run:
		printRunsTable(v)
	case *types.Run:
		printRunDetails(v)
	case []types.WorkerPool:
		printWorkerPoolsTable(v)
	case *types.WorkerPool:
		printWorkerPoolDetails(v)
	case *types.Organization:
		printOrganizationDetails(v)
	case *types.User:
		printUserDetails(v)
	case *types.WorkerPoolCreated:
		printWorkerPoolDetails(&v.Pool)
		fmt.Printf("API Key: %s\n", v.APIKey)
	case *types.Acknowledgment:
		fmt.Println(v.Message)
	case *types.RunCreated:
		fmt.Printf("Run ID: %s\nType: %s\nStatus: %s\nRequires Approval: %t\n", v.RunID, v.Type, v.Status, v.RequiresApproval)
	case *types.RunApproval:
		fmt.Printf("Run ID: %s\nStatus: %s\nApprovals: %d of %d\n", v.RunID, v.Status, v.ApprovalsCounted, v.RequiredApprovals)
	case *types.RunCancel:
		fmt.Printf("Run ID: %s\nStatus: %s\nAction: %s\n", v.RunID, v.Status, v.Action)
	default:
		return fmt.Errorf("unsupported data type for table output")
	}
	return nil
}

const timeFormat = "2006-01-02 15:04:05"

func printSpacesTable(spaces []types.Space) {
	table := tablewriter.NewWriter(os.Stdout)
	table.Header("ID", "Name", "Slug", "Description", "Created At")
	for _, space := range spaces {
		_ = table.Append([]string{space.ID, space.Name, space.Slug, space.Description, space.CreatedAt.Format(timeFormat)})
	}
	_ = table.Render()
}

func printSpaceDetails(space *types.Space) {
	fmt.Printf("ID: %s\n", space.ID)
	fmt.Printf("Name: %s\n", space.Name)
	fmt.Printf("Slug: %s\n", space.Slug)
	fmt.Printf("Description: %s\n", space.Description)
	fmt.Printf("Organization ID: %s\n", space.OrganizationID)
	fmt.Printf("Parent ID: %s\n", space.ParentID)
	fmt.Printf("Stacks: %d\n", space.StackCount)
	fmt.Printf("Created At: %s\n", space.CreatedAt.Format(timeFormat))
	fmt.Printf("Updated At: %s\n", space.UpdatedAt.Format(timeFormat))
}

// stackSource is the repository URL of a raw git source, the provider and
// repository ID of a vcs source (the stack has no repository name), else the
// source type.
func stackSource(src types.StackSource) string {
	switch {
	case src.RawGit != nil:
		return src.RawGit.URL
	case src.VCS != nil:
		return src.VCS.Provider + " " + src.VCS.RepositoryID
	}
	return src.Type
}

func printSourceDetails(src types.StackSource) {
	fmt.Printf("Source: %s\n", stackSource(src))
	if raw := src.RawGit; raw != nil {
		fmt.Printf("Branch: %s\n", raw.Ref.Name)
		fmt.Printf("Path: %s\n", raw.Path)
	}
	if vcs := src.VCS; vcs != nil {
		fmt.Printf("Integration ID: %s\n", vcs.IntegrationID)
		fmt.Printf("Repository ID: %s\n", vcs.RepositoryID)
		fmt.Printf("Branch: %s\n", vcs.Ref.Name)
		fmt.Printf("Path: %s\n", vcs.Path)
	}
}

func printStackSourceUpdate(u *types.StackSourceUpdate) {
	printSourceDetails(u.Source)
	fmt.Printf("Runs on Push: %t\n", u.Triggers.OnPush.Enabled)
	fmt.Printf("Pull Request Plans: %t\n", u.Triggers.OnPullRequest.Enabled)
}

func printStacksTable(stacks []types.Stack) {
	table := tablewriter.NewWriter(os.Stdout)
	table.Header("ID", "Name", "Space ID", "Engine", "Source", "Created At")
	for i := range stacks {
		stack := &stacks[i]
		_ = table.Append([]string{stack.ID, stack.Name, stack.SpaceID, stack.IAC.Engine + " " + stack.IAC.Version,
			stackSource(stack.Source), stack.CreatedAt.Format(timeFormat)})
	}
	_ = table.Render()
}

func printStackDetails(stack *types.Stack) {
	fmt.Printf("ID: %s\n", stack.ID)
	fmt.Printf("Name: %s\n", stack.Name)
	fmt.Printf("Slug: %s\n", stack.Slug)
	fmt.Printf("Space ID: %s\n", stack.SpaceID)
	pool := stack.WorkerPoolID // the create and update answers have no pool name
	if stack.WorkerPoolName != "" {
		pool = fmt.Sprintf("%s (%s)", stack.WorkerPoolName, stack.WorkerPoolID)
	}
	fmt.Printf("Worker Pool: %s\n", pool)
	fmt.Printf("Public Pool Allowed: %t\n", stack.AllowPublicPool)
	fmt.Printf("IaC: %s %s\n", stack.IAC.Engine, stack.IAC.Version)
	fmt.Printf("State Mode: %s\n", stack.StateMode())
	printSourceDetails(stack.Source)
	fmt.Printf("Created At: %s\n", stack.CreatedAt.Format(timeFormat))
	fmt.Printf("Updated At: %s\n", stack.UpdatedAt.Format(timeFormat))
}

func printBundlesTable(bundles []types.Bundle) {
	table := tablewriter.NewWriter(os.Stdout)
	table.Header("ID", "Name", "Slug", "Description", "Stacks", "Created At")
	for _, bundle := range bundles {
		_ = table.Append([]string{bundle.ID, bundle.Name, bundle.Slug, bundle.Description,
			fmt.Sprint(bundle.AttachedStacksCount), bundle.CreatedAt.Format(timeFormat)})
	}
	_ = table.Render()
}

func printBundleDetails(bundle *types.Bundle) {
	fmt.Printf("ID: %s\n", bundle.ID)
	fmt.Printf("Name: %s\n", bundle.Name)
	fmt.Printf("Slug: %s\n", bundle.Slug)
	fmt.Printf("Space ID: %s\n", bundle.SpaceID)
	fmt.Printf("Description: %s\n", bundle.Description)
	fmt.Printf("Labels: %s\n", strings.Join(bundle.Labels, ", "))
	fmt.Printf("Attached Stacks: %d\n", bundle.AttachedStacksCount)
	fmt.Printf("Created At: %s\n", bundle.CreatedAt.Format(timeFormat))
	fmt.Printf("Updated At: %s\n", bundle.UpdatedAt.Format(timeFormat))
}

func printRunsTable(runs []types.Run) {
	table := tablewriter.NewWriter(os.Stdout)
	table.Header("ID", "Stack ID", "Type", "Status", "Triggered At")
	for _, run := range runs {
		_ = table.Append([]string{run.ID, run.StackID, run.Type, run.Status, run.TriggeredAt.Format(timeFormat)})
	}
	_ = table.Render()
}

func printRunDetails(run *types.Run) {
	fmt.Printf("ID: %s\n", run.ID)
	fmt.Printf("Stack ID: %s\n", run.StackID)
	fmt.Printf("Type: %s\n", run.Type)
	fmt.Printf("Status: %s\n", run.Status)
	fmt.Printf("Triggered At: %s\n", run.TriggeredAt.Format(timeFormat))
	if run.GitRef != "" {
		fmt.Printf("Git Ref: %s\n", run.GitRef)
	}
}

func printWorkerPoolsTable(pools []types.WorkerPool) {
	table := tablewriter.NewWriter(os.Stdout)
	table.Header("ID", "Name", "Type", "Active", "Workers", "Created At")
	for _, pool := range pools {
		_ = table.Append([]string{pool.ID, pool.Name, pool.PoolType, fmt.Sprint(pool.Active),
			fmt.Sprint(pool.ActiveWorkersCount), pool.CreatedAt.Format(timeFormat)})
	}
	_ = table.Render()
}

func printWorkerPoolDetails(pool *types.WorkerPool) {
	fmt.Printf("ID: %s\n", pool.ID)
	fmt.Printf("Name: %s\n", pool.Name)
	fmt.Printf("Type: %s\n", pool.PoolType)
	fmt.Printf("Active: %t\n", pool.Active)
	fmt.Printf("Active Workers: %d\n", pool.ActiveWorkersCount)
	fmt.Printf("Created At: %s\n", pool.CreatedAt.Format(timeFormat))
	fmt.Printf("Updated At: %s\n", pool.UpdatedAt.Format(timeFormat))
}

// priorityCell is empty for an auto row (no priority) and the number otherwise, 0 included.
func priorityCell(p *int) string {
	if p == nil {
		return ""
	}
	return fmt.Sprint(*p)
}

func printStackBundlesTable(rows []types.StackBundle) {
	table := tablewriter.NewWriter(os.Stdout)
	table.Header("ID", "Bundle ID", "Bundle Slug", "Source", "Priority", "Attached At")
	for _, row := range rows {
		attached := ""
		if row.AttachedAt != nil {
			attached = row.AttachedAt.Format(timeFormat)
		}
		_ = table.Append([]string{row.ID, row.BundleID, row.BundleSlug, row.Source, priorityCell(row.Priority), attached})
	}
	_ = table.Render()
}

func printVCSRepositoriesTable(repos []types.VCSRepository) {
	table := tablewriter.NewWriter(os.Stdout)
	table.Header("ID", "Full Name", "Provider", "Enabled", "Default Branch")
	for _, repo := range repos {
		_ = table.Append([]string{repo.ID, repo.ProviderRepo.FullName, repo.Provider, fmt.Sprint(repo.Enabled),
			repo.ProviderRepo.DefaultBranch})
	}
	_ = table.Render()
}

func printCloudIntegrationsTable(integrations []types.CloudIntegration) {
	table := tablewriter.NewWriter(os.Stdout)
	table.Header("ID", "Name", "Space ID", "Status", "Role ARN")
	for _, it := range integrations {
		role := ""
		if it.AWS != nil {
			role = it.AWS.RoleARN
		}
		_ = table.Append([]string{it.ID, it.Name, it.SpaceID, it.Status, role})
	}
	_ = table.Render()
}

// boolCell is empty when the API left the field out, and true or false otherwise.
func boolCell(b *bool) string {
	if b == nil {
		return ""
	}
	return fmt.Sprint(*b)
}

// printCloudAttachmentsTable takes Read and Write from the booleans, not from
// permission: permission is only the highest grant.
func printCloudAttachmentsTable(rows []types.CloudAttachment) {
	table := tablewriter.NewWriter(os.Stdout)
	table.Header("ID", "Stack ID", "Read", "Write", "Read External ID", "Write External ID")
	for _, row := range rows {
		_ = table.Append([]string{row.ID, row.StackID, boolCell(row.Read), boolCell(row.Write),
			row.ExternalIDs["read"], row.ExternalIDs["write"]})
	}
	_ = table.Render()
}

func printCloudAttachmentDetails(att *types.CloudAttachment) {
	fmt.Printf("Attachment ID: %s\n", att.ID)
	fmt.Printf("Integration ID: %s\n", att.IntegrationID)
	fmt.Printf("Stack ID: %s\n", att.StackID)
	fmt.Printf("Read: %s\n", boolCell(att.Read))
	fmt.Printf("Write: %s\n", boolCell(att.Write))
	fmt.Printf("Read External ID: %s\n", att.ExternalIDs["read"])
	fmt.Printf("Write External ID: %s\n", att.ExternalIDs["write"])
}

func printUserDetails(user *types.User) {
	org := user.OrganizationID
	if user.Organization != nil && user.Organization.Name != "" {
		org = user.Organization.Name
	}
	fmt.Printf("User ID: %s\n", user.ID)
	fmt.Printf("Email: %s\n", user.Email)
	fmt.Printf("Name: %s\n", user.Name)
	fmt.Printf("Role: %s\n", user.Role)
	fmt.Printf("Organization: %s\n", org)
}

func printOrganizationDetails(org *types.Organization) {
	plan := ""
	if org.Billing != nil {
		plan = org.Billing.Plan
	}
	fmt.Printf("ID: %s\n", org.ID)
	fmt.Printf("Name: %s\n", org.Name)
	fmt.Printf("Slug: %s\n", org.Slug)
	fmt.Printf("Plan: %s\n", plan)
	fmt.Printf("Created At: %s\n", org.CreatedAt.Format(timeFormat))
	if !org.UpdatedAt.IsZero() {
		fmt.Printf("Updated At: %s\n", org.UpdatedAt.Format(timeFormat))
	}
}
