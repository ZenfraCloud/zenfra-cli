// Stack management commands for the Zenfra CLI.
// Provides commands to list and view stack details and bundles.

package cmd

import (
	"errors"
	"fmt"

	"github.com/ZenfraCloud/zenfra-cli/internal/apiclient"
	"github.com/ZenfraCloud/zenfra-cli/internal/formatters"
	"github.com/ZenfraCloud/zenfra-cli/internal/utils"
	"github.com/ZenfraCloud/zenfra-cli/pkg/types"
	"github.com/spf13/cobra"
)

var stackCmd = &cobra.Command{
	Use:   "stack",
	Short: "Manage stacks",
	Long:  `Create, update, delete, list and view stacks within your organization.`,
}

var stackListCmd = &cobra.Command{
	Use:   "list",
	Short: "List stacks (first page, at most 100)",
	Long:  `List stacks, optionally filtered by space: the first page from the API, at most 100.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		spaceID, _ := cmd.Flags().GetString("space-id")

		client := apiclient.New()
		stacks, err := client.ListStacks(spaceID)
		if err != nil {
			return err
		}

		if err := formatters.PrintOutput(stacks); err != nil {
			return err
		}
		noteFullPage(cmd, len(stacks), 100, "stacks")
		return nil
	},
}

var stackGetCmd = &cobra.Command{
	Use:   "get <stack-id>",
	Short: "Get stack details",
	Long:  `Display detailed information about a specific stack.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		stackID := args[0]

		client := apiclient.New()
		stack, err := client.GetStackDetails(stackID)
		if err != nil {
			return fmt.Errorf("failed to get stack details: %w", err)
		}

		return formatters.PrintOutput(stack)
	},
}

var stackListBundlesCmd = &cobra.Command{
	Use:   "list-bundles <stack-id>",
	Short: "List bundles attached to a stack",
	Long:  `List all configuration bundles attached to a specific stack.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		stackID := args[0]

		client := apiclient.New()
		bundles, err := client.ListStackBundles(stackID)
		if err != nil {
			return fmt.Errorf("failed to list stack bundles: %w", err)
		}

		return formatters.PrintOutput(bundles)
	},
}

var stackCreateRequired = []string{"name", "space-id", "engine", "engine-version"}

// stateModeValues explains the values of --state-mode, in the create help and
// in the error for a missing or wrong value.
const stateModeValues = `  managed   Zenfra stores and locks the Terraform state; the code declares no backend block.
  external  The code declares its own backend "s3" block; Zenfra never reads or writes the state.`

// vcsSourceFlags give a source through a VCS integration; they go together.
var vcsSourceFlags = []string{"vcs-provider", "vcs-integration-id", "vcs-repository-id"}

// flagValue returns the value of a string flag of cmd.
func flagValue(cmd *cobra.Command, name string) string {
	v, _ := cmd.Flags().GetString(name)
	return v
}

// newStackSource builds a raw_git source from --git-repository, or with vcs a
// vcs source from the --vcs-* flags, on the branch and path given.
func newStackSource(cmd *cobra.Command, vcs bool, branch, path string) types.StackSource {
	ref := types.StackSourceRef{Type: "branch", Name: branch}
	if vcs {
		return types.StackSource{Type: "vcs", VCS: &types.StackSourceVCS{
			Provider:      flagValue(cmd, "vcs-provider"),
			IntegrationID: flagValue(cmd, "vcs-integration-id"),
			RepositoryID:  flagValue(cmd, "vcs-repository-id"),
			Ref:           ref,
			Path:          path,
		}}
	}
	return types.StackSource{Type: "raw_git", RawGit: &types.StackSourceRawGit{
		URL: flagValue(cmd, "git-repository"), Ref: ref, Path: path,
	}}
}

var stackCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a new stack",
	Long: `Create a new stack in a space. Its source is either a Git repository URL
(--git-repository) or a repository of a VCS integration (--vcs-provider,
--vcs-integration-id and --vcs-repository-id together). 'zenfra stack get'
of a stack that uses the integration shows its provider and integration ID;
'zenfra vcs-integration list-repositories <integration-id>' shows the
repository IDs. The server checks the engine, the version and the source.

--state-mode says who owns the Terraform state. It has no default, and it
cannot be changed after the stack is created:
` + stateModeValues + `

--cloud-integration-id with --cloud-integration-permission attaches a cloud
integration to the new stack; the two flags go together. The permission has
no default:
` + permissionValues + `
The integration is checked before the stack is created: it must be in the
space of the stack or a parent space of it, and active. It is attached after
the stack is created. When the create itself cannot be confirmed, nothing
is attached. When the attach fails or its answer cannot be confirmed, the
stack stays: the command exits with status 1, prints nothing on stdout, and
tells how to check the attachments before you attach again.
'zenfra cloud-integration' attaches, detaches and lists integrations later.`,
	// PreRunE runs before Cobra's required-flag and flag-group checks, so a
	// missing and a wrong value get the same message. Exact values only.
	PreRunE: func(cmd *cobra.Command, args []string) error {
		if m := flagValue(cmd, "state-mode"); m != "managed" && m != "external" {
			return fmt.Errorf("--state-mode must be managed or external; it cannot be changed after creation:\n%s", stateModeValues)
		}
		f := cmd.Flags()
		id, perm := f.Changed("cloud-integration-id"), f.Changed("cloud-integration-permission")
		if !id && !perm {
			return nil
		}
		if !id || !perm {
			return errors.New("--cloud-integration-id and --cloud-integration-permission go together")
		}
		if err := notBlank("--cloud-integration-id", flagValue(cmd, "cloud-integration-id")); err != nil {
			return err
		}
		_, _, err := attachPermission("--cloud-integration-permission", flagValue(cmd, "cloud-integration-permission"))
		return err
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		flag := func(name string) string { return flagValue(cmd, name) }
		// The flag groups decide the source by presence; a flag given as ""
		// still counts as present, so the source is chosen by Changed.
		vcs := !cmd.Flags().Changed("git-repository")
		required := append([]string{}, stackCreateRequired...)
		if vcs {
			required = append(required, vcsSourceFlags...)
		} else {
			required = append(required, "git-repository")
		}
		// MarkFlagRequired and the flag groups accept an explicit "" or spaces; refuse them here.
		for _, name := range required {
			if err := utils.ValidateRequired(name, flag(name)); err != nil {
				return err
			}
		}
		req := &types.CreateStackRequest{
			SpaceID:         flag("space-id"),
			Name:            flag("name"),
			Slug:            flag("slug"),
			WorkerPoolID:    flag("worker-pool-id"),
			IAC:             types.IACTool{Engine: flag("engine"), Version: flag("engine-version")},
			Source:          newStackSource(cmd, vcs, flag("git-branch"), flag("git-path")),
			StateManagement: types.StackStateManagement{Mode: flag("state-mode")},
		}

		client := apiclient.New()
		integrationID, permission := flag("cloud-integration-id"), flag("cloud-integration-permission")
		attach := cmd.Flags().Changed("cloud-integration-id")
		if attach {
			if err := integrationInScope(client, integrationID, req.SpaceID); err != nil {
				return err
			}
		}
		var stack *types.Stack
		var err error
		if !attach {
			stack, err = client.CreateStack(req)
		} else if stack, err = client.CreateStackConfirmed(req); err == nil && !objectID(stack.ID) {
			err = errors.New("the answer has no valid stack ID")
		}
		if err != nil {
			var apiErr *apiclient.APIError
			if !attach || errors.As(err, &apiErr) {
				return fmt.Errorf("failed to create stack: %w", err)
			}
			// The stack can exist, but which one is not known: no grant.
			cmd.SilenceUsage = true
			return fmt.Errorf("the create of stack %q could not be confirmed: %s, so no cloud integration was attached. "+
				"A stack can exist although its create was not confirmed: check with 'zenfra stack list --space-id %s' "+
				"before you create it again", req.Name, err, req.SpaceID)
		}
		// Another mode in the answer: no output, so a script does not go on
		// with the stack. No delete and no retry; the user decides.
		if got := stack.StateMode(); got != req.StateManagement.Mode {
			cmd.SilenceUsage = true
			return fmt.Errorf("stack %s was created, but the API reports state mode %q, not the requested %q. "+
				"Do not run it. To delete it: zenfra stack delete %s", stack.ID, got, req.StateManagement.Mode, stack.ID)
		}

		// After the create, any failure of the attach gives no output and the
		// same steps: look first, then attach with the same permission. No
		// detach, no delete and no retry.
		var att *types.CloudAttachment
		if attach {
			read, write, _ := attachPermission("--cloud-integration-permission", permission)
			if att, err = attachConfirmed(client, integrationID, stack.ID, read, write); err != nil {
				cmd.SilenceUsage = true
				return fmt.Errorf("stack %s was created, but the attach of cloud integration %s failed or could not be confirmed: %s",
					stack.ID, integrationID, attachFailure(err, integrationID, stack.ID, req.SpaceID, permission, read, write))
			}
		}

		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Stack '%s' created successfully!\n", stack.Name)
		// No external ID here: a custom one would go into CI logs.
		if att != nil {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Cloud integration %s attached to stack %s (attachment %s, permission %s). "+
				"For its external IDs: zenfra cloud-integration list-attachments %s\n", integrationID, stack.ID, att.ID, permission, integrationID)
		}
		return formatters.PrintOutput(stack)
	},
}

// stackSourceFlags are the flags of stack update that change the source.
var stackSourceFlags = append([]string{"git-repository", "git-branch", "git-path"}, vcsSourceFlags...)

// updatedSource is the source that stack update sends. A complete source
// (a repository, --git-branch and --git-path) is built from the flags alone.
// Otherwise the stack is read first and keeps the repository, branch and
// path that the flags do not give.
func updatedSource(cmd *cobra.Command, client *apiclient.Client, stackID string) (*types.StackSource, error) {
	f := cmd.Flags()
	git, vcs := f.Changed("git-repository"), f.Changed("vcs-repository-id")
	branch, path := flagValue(cmd, "git-branch"), flagValue(cmd, "git-path")
	if (git || vcs) && f.Changed("git-branch") && f.Changed("git-path") {
		src := newStackSource(cmd, vcs, branch, path)
		return &src, nil
	}

	// The read and the write are not one operation: a source change that
	// someone else makes between them is overwritten.
	stack, err := client.GetStackDetails(stackID)
	if err != nil {
		return nil, fmt.Errorf("failed to get stack details: %w", err)
	}
	cur := stack.Source
	var ref types.StackSourceRef
	var curPath string
	// Keep only a source whose type names its one arm, so a write never
	// changes the type of a source the CLI does not know.
	switch {
	case cur.Type == "raw_git" && cur.RawGit != nil && cur.VCS == nil:
		ref, curPath = cur.RawGit.Ref, cur.RawGit.Path
	case cur.Type == "vcs" && cur.VCS != nil && cur.RawGit == nil:
		ref, curPath = cur.VCS.Ref, cur.VCS.Path
	default:
		return nil, fmt.Errorf("stack %s has a source of type %q: give --git-repository or the --vcs-* flags, with --git-branch and --git-path", stackID, cur.Type)
	}
	if !f.Changed("git-branch") {
		branch = ref.Name
	}
	if !f.Changed("git-path") {
		path = curPath
	}
	if git || vcs {
		src := newStackSource(cmd, vcs, branch, path)
		return &src, nil
	}
	ref = types.StackSourceRef{Type: "branch", Name: branch}
	if cur.RawGit != nil {
		raw := *cur.RawGit
		raw.Ref, raw.Path = ref, path
		return &types.StackSource{Type: "raw_git", RawGit: &raw}, nil
	}
	v := *cur.VCS
	v.Ref, v.Path = ref, path
	return &types.StackSource{Type: "vcs", VCS: &v}, nil
}

var stackUpdateCmd = &cobra.Command{
	Use:   "update <stack-id>",
	Short: "Update an existing stack",
	Long: `Update a stack's name, worker pool or source. Only the flags you give are
changed.
--worker-pool-id moves the stack to that private pool and turns off the public
pool; --worker-pool-id "" leaves the stack unassigned.
The source is a Git repository URL (--git-repository) or a repository of a VCS
integration (--vcs-provider, --vcs-integration-id and --vcs-repository-id
together). --git-branch and --git-path change the branch and the path within
the repository (--git-path "" is the repository root); the source keeps what
you do not give. A change to a Git repository URL turns off the stack's runs on
push and its pull request plans.
A change of the source alone needs an API key with at least the Write role;
a change with --name or --worker-pool-id needs the Admin role.
To attach or detach a cloud integration, use 'zenfra cloud-integration attach'
and 'zenfra cloud-integration detach'; 'zenfra cloud-integration
list-attachments' lists the stacks of an integration.
The state mode (managed or external) is fixed when the stack is created. To
use the other mode, create a new stack; Zenfra does not move existing state
to it.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		f := cmd.Flags()
		req := &types.UpdateStackRequest{}
		if f.Changed("name") {
			name, _ := f.GetString("name")
			req.Name = &name
		}
		if f.Changed("worker-pool-id") {
			poolID, _ := f.GetString("worker-pool-id")
			public := false
			req.WorkerPoolID, req.AllowPublicPool = &poolID, &public
		}
		sourceChanged := false
		for _, name := range stackSourceFlags {
			if !f.Changed(name) {
				continue
			}
			sourceChanged = true
			// --git-path "" is the repository root; every other source flag needs a value.
			if name == "git-path" {
				continue
			}
			if err := utils.ValidateRequired(name, flagValue(cmd, name)); err != nil {
				return err
			}
		}
		if req.Name == nil && req.WorkerPoolID == nil && !sourceChanged {
			return fmt.Errorf("give --name, --worker-pool-id or a source flag (--git-repository, --vcs-*, --git-branch, --git-path)")
		}

		client := apiclient.New()
		if sourceChanged {
			src, err := updatedSource(cmd, client, args[0])
			if err != nil {
				return err
			}
			req.Source = src
		}
		// One PUT, never two (a partial source reads the stack first): the
		// general update writes every field it is given in one write, and a
		// refusal is not tried again through the other route.
		if req.Name == nil && req.WorkerPoolID == nil {
			// A source-only change takes the source route, which needs Write
			// on the stack's space; the general update needs Admin.
			updated, err := client.UpdateStackSource(args[0], req.Source)
			if err != nil {
				return fmt.Errorf("failed to update stack source: %w", err)
			}
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Source of stack '%s' updated successfully!\n", args[0])
			return formatters.PrintOutput(updated)
		}
		stack, err := client.UpdateStack(args[0], req)
		if err != nil {
			return fmt.Errorf("failed to update stack: %w", err)
		}

		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Stack '%s' updated successfully!\n", stack.Name)
		return formatters.PrintOutput(stack)
	},
}

var stackDeleteCmd = &cobra.Command{
	Use:   "delete <stack-id>",
	Short: "Delete a stack",
	Long:  `Delete a stack from your organization. This action cannot be undone.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		stackID := args[0]
		skipConfirmation, _ := cmd.Flags().GetBool("yes")

		// Get stack details for confirmation
		client := apiclient.New()
		stack, err := client.GetStackDetails(stackID)
		if err != nil {
			return fmt.Errorf("failed to get stack details: %w", err)
		}

		confirmed, err := utils.ConfirmAction(
			fmt.Sprintf("Are you sure you want to delete stack '%s' (%s)?", stack.Name, stack.ID),
			skipConfirmation,
		)
		if err != nil {
			return err
		}
		if !confirmed {
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Delete operation cancelled.")
			return nil
		}

		if err := client.DeleteStack(stackID); err != nil {
			return fmt.Errorf("failed to delete stack: %w", err)
		}

		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Stack '%s' deleted successfully!\n", stack.Name)
		return nil
	},
}

var stackAttachBundleCmd = &cobra.Command{
	Use:   "attach-bundle <stack-id>",
	Short: "Attach a configuration bundle to a stack",
	Long:  `Attach a configuration bundle to a stack.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		stackID := args[0]
		bundleID, _ := cmd.Flags().GetString("bundle-id")

		if err := utils.ValidateRequired("bundle-id", bundleID); err != nil {
			return err
		}

		req := &types.AttachBundleRequest{BundleID: bundleID}

		client := apiclient.New()
		if err := client.AttachBundleToStack(stackID, req); err != nil {
			return fmt.Errorf("failed to attach bundle to stack: %w", err)
		}

		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Bundle '%s' attached to stack '%s' successfully!\n", bundleID, stackID)
		return nil
	},
}

var stackDetachBundleCmd = &cobra.Command{
	Use:   "detach-bundle <stack-id>",
	Short: "Detach a configuration bundle from a stack",
	Long:  `Detach a configuration bundle from a stack.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		stackID := args[0]
		bundleID, _ := cmd.Flags().GetString("bundle-id")

		if err := utils.ValidateRequired("bundle-id", bundleID); err != nil {
			return err
		}

		req := &types.DetachBundleRequest{
			BundleID: bundleID,
		}

		client := apiclient.New()
		if err := client.DetachBundleFromStack(stackID, req); err != nil {
			return fmt.Errorf("failed to detach bundle from stack: %w", err)
		}

		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Bundle '%s' detached from stack '%s' successfully!\n", bundleID, stackID)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(stackCmd)
	stackCmd.AddCommand(stackListCmd)
	stackCmd.AddCommand(stackGetCmd)
	stackCmd.AddCommand(stackListBundlesCmd)
	stackCmd.AddCommand(stackCreateCmd)
	stackCmd.AddCommand(stackUpdateCmd)
	stackCmd.AddCommand(stackDeleteCmd)
	stackCmd.AddCommand(stackAttachBundleCmd)
	stackCmd.AddCommand(stackDetachBundleCmd)

	// List command flags
	stackListCmd.Flags().String("space-id", "", "Filter stacks by space ID")

	// Create command flags
	stackCreateCmd.Flags().StringP("name", "n", "", "Name of the stack (required)")
	stackCreateCmd.Flags().String("space-id", "", "Space ID where the stack will be created (required)")
	stackCreateCmd.Flags().String("slug", "", "Slug of the stack; the server derives one from the name when omitted")
	stackCreateCmd.Flags().String("engine", "", "IaC engine: terraform or opentofu (required)")
	stackCreateCmd.Flags().String("engine-version", "", "IaC engine version, such as 1.8.0 (required)")
	stackCreateCmd.Flags().String("worker-pool-id", "", "Private worker pool ID; omitting it leaves the stack unassigned")
	stackCreateCmd.Flags().String("git-repository", "", "Git repository URL (a source without a VCS integration)")
	stackCreateCmd.Flags().String("vcs-provider", "", "Provider of the VCS integration: github, gitlab, bitbucket or azure_devops")
	stackCreateCmd.Flags().String("vcs-integration-id", "", "VCS integration ID")
	stackCreateCmd.Flags().String("vcs-repository-id", "", "Repository ID within that VCS integration")
	stackCreateCmd.Flags().String("git-branch", "main", "Git branch to use")
	stackCreateCmd.Flags().String("git-path", "", "Path within the repository; the repository root when omitted")
	stackCreateCmd.Flags().String("state-mode", "", "Who owns the Terraform state: managed or external (required; cannot be changed later)")
	for _, name := range stackCreateRequired {
		_ = stackCreateCmd.MarkFlagRequired(name)
	}
	// Checked in PreRunE, not in stackCreateRequired; marked for the help.
	_ = stackCreateCmd.MarkFlagRequired("state-mode")
	stackCreateCmd.MarkFlagsRequiredTogether(vcsSourceFlags...)
	stackCreateCmd.MarkFlagsMutuallyExclusive("git-repository", "vcs-repository-id")
	stackCreateCmd.MarkFlagsOneRequired("git-repository", "vcs-repository-id")
	stackCreateCmd.Flags().String("cloud-integration-id", "", "Cloud integration to attach to the new stack")
	stackCreateCmd.Flags().String("cloud-integration-permission", "", "read or write (with --cloud-integration-id; no default)")
	stackCreateCmd.MarkFlagsRequiredTogether("cloud-integration-id", "cloud-integration-permission")

	// Update command flags
	stackUpdateCmd.Flags().StringP("name", "n", "", "New name for the stack")
	stackUpdateCmd.Flags().String("worker-pool-id", "", "Private worker pool ID; \"\" leaves the stack unassigned")
	stackUpdateCmd.Flags().String("git-repository", "", "New Git repository URL (a source without a VCS integration)")
	stackUpdateCmd.Flags().String("vcs-provider", "", "Provider of the VCS integration: github, gitlab, bitbucket or azure_devops")
	stackUpdateCmd.Flags().String("vcs-integration-id", "", "VCS integration ID")
	stackUpdateCmd.Flags().String("vcs-repository-id", "", "Repository ID within that VCS integration")
	stackUpdateCmd.Flags().String("git-branch", "", "New Git branch; the current one when omitted")
	stackUpdateCmd.Flags().String("git-path", "", "New path within the repository; the current one when omitted, \"\" for the root")
	stackUpdateCmd.MarkFlagsRequiredTogether(vcsSourceFlags...)
	stackUpdateCmd.MarkFlagsMutuallyExclusive("git-repository", "vcs-repository-id")

	// Delete command flags
	stackDeleteCmd.Flags().BoolP("yes", "y", false, "Skip confirmation prompt")

	// Attach bundle command flags
	stackAttachBundleCmd.Flags().String("bundle-id", "", "Bundle ID to attach (required)")
	_ = stackAttachBundleCmd.MarkFlagRequired("bundle-id")

	// Detach bundle command flags
	stackDetachBundleCmd.Flags().String("bundle-id", "", "Bundle ID to detach (required)")
	_ = stackDetachBundleCmd.MarkFlagRequired("bundle-id")
}
