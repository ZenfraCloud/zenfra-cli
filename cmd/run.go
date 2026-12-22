// Run management commands for the Zenfra CLI.
// Provides commands to list, view, create, approve and cancel runs.

package cmd

import (
	"fmt"
	"strings"

	"github.com/ZenfraCloud/zenfra-cli/internal/apiclient"
	"github.com/ZenfraCloud/zenfra-cli/internal/formatters"
	"github.com/ZenfraCloud/zenfra-cli/internal/utils"
	"github.com/ZenfraCloud/zenfra-cli/pkg/types"
	"github.com/spf13/cobra"
)

var runCmd = &cobra.Command{
	Use:   "run",
	Short: "Manage runs",
	Long:  `Create, manage, list and view infrastructure runs.`,
}

var runListCmd = &cobra.Command{
	Use:   "list",
	Short: "List runs (first page, at most 20)",
	Long:  `List runs, optionally filtered by stack: the first page from the API, at most 20.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		stackID, _ := cmd.Flags().GetString("stack-id")

		client := apiclient.New()
		runs, err := client.ListRuns(stackID)
		if err != nil {
			return err
		}

		if err := formatters.PrintOutput(runs); err != nil {
			return err
		}
		noteFullPage(cmd, len(runs), 20, "runs")
		return nil
	},
}

var runGetCmd = &cobra.Command{
	Use:   "get <run-id>",
	Short: "Get run details",
	Long:  `Display detailed information about a specific run.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		runID := args[0]

		client := apiclient.New()
		run, err := client.GetRunDetails(runID)
		if err != nil {
			return fmt.Errorf("failed to get run details: %w", err)
		}

		return formatters.PrintOutput(run)
	},
}

var runCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a new run",
	Long: `Create a new infrastructure run for a stack.

Run types:
  TRACKED   plan, wait for approval, then apply
  PROPOSED  plan only (PLAN is an alias)
  DESTROY   plan the destruction of the stack's resources, wait for approval, then destroy
  TASK      reserved: custom task commands are not supported yet

A DESTROY run with nothing to destroy finishes without approval.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		stackID, _ := cmd.Flags().GetString("stack-id")
		runType, _ := cmd.Flags().GetString("type")
		variables, _ := cmd.Flags().GetStringArray("variable")

		if err := utils.ValidateRequired("stack-id", stackID); err != nil {
			return err
		}
		if err := utils.ValidateRequired("type", runType); err != nil {
			return err
		}
		vars, err := runtimeVariables(variables)
		if err != nil {
			return err
		}

		client := apiclient.New()
		run, err := client.CreateRun(&types.CreateRunRequest{Type: runType, StackID: stackID, RuntimeVariables: vars})
		if err != nil {
			return fmt.Errorf("failed to create run: %w", err)
		}

		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Run %s created (%s, %s).\n", run.RunID, run.Type, run.Status)
		return formatters.PrintOutput(run)
	},
}

// runtimeVariables reads --variable KEY=VALUE pairs. The value is kept as
// given, commas and "=" included; the key must not be empty. An error never
// repeats the pair.
func runtimeVariables(pairs []string) (map[string]string, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	vars := make(map[string]string, len(pairs))
	for i, pair := range pairs {
		key, value, ok := strings.Cut(pair, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			// The pair can hold a secret value, so the error names only its position.
			return nil, fmt.Errorf("invalid --variable (number %d): use KEY=VALUE", i+1)
		}
		vars[key] = value
	}
	return vars, nil
}

var runApproveCmd = &cobra.Command{
	Use:     "approve <run-id>",
	Aliases: []string{"confirm"},
	Short:   "Approve a run",
	Long: `Approve a TRACKED or DESTROY run that is AWAITING_APPROVAL. When the run
needs more than one approval, the run applies after the last required approval.
Approving a DESTROY run destroys the resources its plan lists.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client := apiclient.New()
		approval, err := client.ApproveRun(args[0])
		if err != nil {
			return fmt.Errorf("failed to approve run: %w", err)
		}

		if !approval.Transitioned && approval.Status == "AWAITING_APPROVAL" {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Approval %d of %d recorded, run still AWAITING_APPROVAL.\n",
				approval.ApprovalsCounted, approval.RequiredApprovals)
		} else {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Approval recorded, run status is now %s.\n", approval.Status)
		}
		return formatters.PrintOutput(approval)
	},
}

// cancelMessage tells what a cancel request did, from the API action.
func cancelMessage(c *types.RunCancel) string {
	switch c.Action {
	case "cancel_requested":
		// grace_deadline is not the time the run stops: the worker and the
		// server decide that later, so no time is printed.
		return fmt.Sprintf("Cancellation requested for run %s. To check its status, run 'zenfra run get %s'.", c.RunID, c.RunID)
	case "cancelled_immediately":
		return fmt.Sprintf("Run %s cancelled.", c.RunID)
	case "already_cancelled":
		return fmt.Sprintf("Cancellation was already requested for run %s.", c.RunID)
	case "already_terminal":
		return fmt.Sprintf("Run %s already finished (%s).", c.RunID, c.Status)
	default:
		return fmt.Sprintf("Run %s: cancel answered %q, status %s.", c.RunID, c.Action, c.Status)
	}
}

var runCancelCmd = &cobra.Command{
	Use:   "cancel <run-id>",
	Short: "Cancel a run",
	Long:  `Cancel a running or pending run.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		runID := args[0]
		skipConfirmation, _ := cmd.Flags().GetBool("yes")

		// Get run details for confirmation
		client := apiclient.New()
		run, err := client.GetRunDetails(runID)
		if err != nil {
			return fmt.Errorf("failed to get run details: %w", err)
		}

		confirmed, err := utils.ConfirmAction(
			fmt.Sprintf("Are you sure you want to cancel run '%s' (Type: %s, Status: %s)?", run.ID, run.Type, run.Status),
			skipConfirmation,
		)
		if err != nil {
			return err
		}
		if !confirmed {
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Cancel operation cancelled.")
			return nil
		}

		result, err := client.CancelRun(runID)
		if err != nil {
			return fmt.Errorf("failed to cancel run: %w", err)
		}

		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), cancelMessage(result))
		return formatters.PrintOutput(result)
	},
}

var runLogsCmd = &cobra.Command{
	Use:   "logs <run-id>",
	Short: "View run logs",
	Long:  `View logs from a run execution.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		runID := args[0]

		client := apiclient.New()
		logs, err := client.GetRunLogs(runID)
		if err != nil {
			return fmt.Errorf("failed to get run logs: %w", err)
		}

		fmt.Print(logs)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(runCmd)
	runCmd.AddCommand(runListCmd)
	runCmd.AddCommand(runGetCmd)
	runCmd.AddCommand(runCreateCmd)
	runCmd.AddCommand(runApproveCmd)
	runCmd.AddCommand(runCancelCmd)
	runCmd.AddCommand(runLogsCmd)

	// List command flags
	runListCmd.Flags().String("stack-id", "", "Filter runs by stack ID")

	// Create command flags
	runCreateCmd.Flags().String("stack-id", "", "Stack ID to create run for (required)")
	runCreateCmd.Flags().StringP("type", "t", "", "Type of run: TRACKED, PROPOSED (alias PLAN), DESTROY or TASK (reserved) (required)")
	runCreateCmd.Flags().StringArrayP("variable", "v", nil, "Runtime variable KEY=VALUE; repeat for more")
	_ = runCreateCmd.MarkFlagRequired("stack-id")
	_ = runCreateCmd.MarkFlagRequired("type")

	// Cancel command flags
	runCancelCmd.Flags().BoolP("yes", "y", false, "Skip confirmation prompt")
}
