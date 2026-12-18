// Worker pool management commands for the Zenfra CLI.
// Provides commands to list and view worker pool details.

package cmd

import (
	"fmt"

	"github.com/ZenfraCloud/zenfra-cli/internal/apiclient"
	"github.com/ZenfraCloud/zenfra-cli/internal/formatters"
	"github.com/ZenfraCloud/zenfra-cli/internal/utils"
	"github.com/ZenfraCloud/zenfra-cli/pkg/types"
	"github.com/spf13/cobra"
)

var workerPoolCmd = &cobra.Command{
	Use:   "worker-pool",
	Short: "Manage worker pools",
	Long:  `Create, update, delete, list and view worker pools.`,
}

var workerPoolListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all worker pools",
	Long:  `List all worker pools in your organization.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		client := apiclient.New()
		pools, err := client.ListWorkerPools()
		if err != nil {
			return err
		}

		return formatters.PrintOutput(pools)
	},
}

var workerPoolGetCmd = &cobra.Command{
	Use:   "get <pool-id>",
	Short: "Get worker pool details",
	Long:  `Display detailed information about a specific worker pool.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		poolID := args[0]

		client := apiclient.New()
		pool, err := client.GetWorkerPoolDetails(poolID)
		if err != nil {
			return fmt.Errorf("failed to get worker pool details: %w", err)
		}

		return formatters.PrintOutput(pool)
	},
}

var workerPoolCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a new private worker pool",
	Long: `Create a new private worker pool in your organization. The answer holds
the pool's worker API key; the API never shows it again.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		name, _ := cmd.Flags().GetString("name")
		if err := utils.ValidateRequired("name", name); err != nil {
			return err
		}

		client := apiclient.New()
		created, err := client.CreateWorkerPool(&types.CreateWorkerPoolRequest{Name: name})
		if err != nil {
			return fmt.Errorf("failed to create worker pool: %w", err)
		}

		_, _ = fmt.Fprintf(cmd.ErrOrStderr(),
			"Worker pool '%s' created. Store its API key now: it is not shown again.\n", created.Pool.Name)
		return formatters.PrintOutput(created)
	},
}

var workerPoolUpdateCmd = &cobra.Command{
	Use:   "update <pool-id>",
	Short: "Update an existing worker pool",
	Long:  `Rename a worker pool or turn it on or off. Only the flags you give are changed.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		req := &types.UpdateWorkerPoolRequest{}
		if cmd.Flags().Changed("name") {
			name, _ := cmd.Flags().GetString("name")
			req.Name = &name
		}
		if cmd.Flags().Changed("active") {
			active, _ := cmd.Flags().GetBool("active")
			req.Active = &active
		}
		if req.Name == nil && req.Active == nil {
			return fmt.Errorf("give --name or --active")
		}

		client := apiclient.New()
		pool, err := client.UpdateWorkerPool(args[0], req)
		if err != nil {
			return fmt.Errorf("failed to update worker pool: %w", err)
		}

		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Worker pool '%s' updated successfully!\n", pool.Name)
		return formatters.PrintOutput(pool)
	},
}

var workerPoolDeleteCmd = &cobra.Command{
	Use:   "delete <pool-id>",
	Short: "Delete a worker pool",
	Long:  `Delete a private worker pool from your organization. This action cannot be undone.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		poolID := args[0]
		skipConfirmation, _ := cmd.Flags().GetBool("yes")

		// Get worker pool details for confirmation
		client := apiclient.New()
		pool, err := client.GetWorkerPoolDetails(poolID)
		if err != nil {
			return fmt.Errorf("failed to get worker pool details: %w", err)
		}

		confirmed, err := utils.ConfirmAction(
			fmt.Sprintf("Are you sure you want to delete worker pool '%s' (%s)?", pool.Name, pool.ID),
			skipConfirmation,
		)
		if err != nil {
			return err
		}
		if !confirmed {
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Delete operation cancelled.")
			return nil
		}

		if err := client.DeleteWorkerPool(poolID); err != nil {
			return fmt.Errorf("failed to delete worker pool: %w", err)
		}

		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Worker pool '%s' deleted successfully!\n", pool.Name)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(workerPoolCmd)
	workerPoolCmd.AddCommand(workerPoolListCmd)
	workerPoolCmd.AddCommand(workerPoolGetCmd)
	workerPoolCmd.AddCommand(workerPoolCreateCmd)
	workerPoolCmd.AddCommand(workerPoolUpdateCmd)
	workerPoolCmd.AddCommand(workerPoolDeleteCmd)

	// Create command flags
	workerPoolCreateCmd.Flags().StringP("name", "n", "", "Name of the worker pool (required)")
	_ = workerPoolCreateCmd.MarkFlagRequired("name")

	// Update command flags
	workerPoolUpdateCmd.Flags().StringP("name", "n", "", "New name for the worker pool")
	workerPoolUpdateCmd.Flags().Bool("active", false, "Turn the pool on (--active) or off (--active=false)")

	// Delete command flags
	workerPoolDeleteCmd.Flags().BoolP("yes", "y", false, "Skip confirmation prompt")
}
