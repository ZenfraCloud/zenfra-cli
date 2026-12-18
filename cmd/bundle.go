// Bundle management commands for the Zenfra CLI.
// Provides commands to list, view, create, update and delete configuration bundles.

package cmd

import (
	"fmt"

	"github.com/ZenfraCloud/zenfra-cli/internal/apiclient"
	"github.com/ZenfraCloud/zenfra-cli/internal/formatters"
	"github.com/ZenfraCloud/zenfra-cli/internal/utils"
	"github.com/ZenfraCloud/zenfra-cli/pkg/types"
	"github.com/spf13/cobra"
)

var bundleCmd = &cobra.Command{
	Use:   "bundle",
	Short: "Manage configuration bundles",
	Long:  `Create, update, delete, list and view configuration bundles.`,
}

var bundleListCmd = &cobra.Command{
	Use:   "list",
	Short: "List bundles (first page, at most 50)",
	Long:  `List the configuration bundles in your organization: the first page from the API, at most 50.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		client := apiclient.New()
		bundles, err := client.ListBundles()
		if err != nil {
			return err
		}

		if err := formatters.PrintOutput(bundles); err != nil {
			return err
		}
		noteFullPage(cmd, len(bundles), 50, "bundles")
		return nil
	},
}

var bundleGetCmd = &cobra.Command{
	Use:   "get <bundle-id>",
	Short: "Get bundle details",
	Long:  `Display detailed information about a specific configuration bundle.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		bundleID := args[0]

		client := apiclient.New()
		bundle, err := client.GetBundleDetails(bundleID)
		if err != nil {
			return fmt.Errorf("failed to get bundle details: %w", err)
		}

		return formatters.PrintOutput(bundle)
	},
}

var bundleCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a new configuration bundle",
	Long: `Create a new, empty configuration bundle. The slug must be unique in the
organization. Add variables and files in the web app.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		name, _ := cmd.Flags().GetString("name")
		slug, _ := cmd.Flags().GetString("slug")
		description, _ := cmd.Flags().GetString("description")

		if err := utils.ValidateRequired("name", name); err != nil {
			return err
		}
		if err := utils.ValidateRequired("slug", slug); err != nil {
			return err
		}

		client := apiclient.New()
		bundle, err := client.CreateBundle(&types.CreateBundleRequest{Name: name, Slug: slug, Description: description})
		if err != nil {
			return fmt.Errorf("failed to create bundle: %w", err)
		}

		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Bundle '%s' created successfully!\n", bundle.Name)
		return formatters.PrintOutput(bundle)
	},
}

var bundleUpdateCmd = &cobra.Command{
	Use:   "update <bundle-id>",
	Short: "Update the description of a configuration bundle",
	Long:  `Update the description of a configuration bundle; --description "" clears it.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		description, _ := cmd.Flags().GetString("description")

		client := apiclient.New()
		ack, err := client.UpdateBundle(args[0], &types.UpdateBundleRequest{Description: &description})
		if err != nil {
			return fmt.Errorf("failed to update bundle: %w", err)
		}

		return formatters.PrintOutput(ack)
	},
}

var bundleDeleteCmd = &cobra.Command{
	Use:   "delete <bundle-id>",
	Short: "Delete a configuration bundle",
	Long:  `Delete a configuration bundle from your organization. This action cannot be undone.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		bundleID := args[0]
		skipConfirmation, _ := cmd.Flags().GetBool("yes")

		// Get bundle details for confirmation
		client := apiclient.New()
		bundle, err := client.GetBundleDetails(bundleID)
		if err != nil {
			return fmt.Errorf("failed to get bundle details: %w", err)
		}

		confirmed, err := utils.ConfirmAction(
			fmt.Sprintf("Are you sure you want to delete bundle '%s' (%s)?", bundle.Name, bundle.ID),
			skipConfirmation,
		)
		if err != nil {
			return err
		}
		if !confirmed {
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Delete operation cancelled.")
			return nil
		}

		if err := client.DeleteBundle(bundleID); err != nil {
			return fmt.Errorf("failed to delete bundle: %w", err)
		}

		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Bundle '%s' deleted successfully!\n", bundle.Name)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(bundleCmd)
	bundleCmd.AddCommand(bundleListCmd)
	bundleCmd.AddCommand(bundleGetCmd)
	bundleCmd.AddCommand(bundleCreateCmd)
	bundleCmd.AddCommand(bundleUpdateCmd)
	bundleCmd.AddCommand(bundleDeleteCmd)

	// Create command flags
	bundleCreateCmd.Flags().StringP("name", "n", "", "Name of the bundle (required)")
	bundleCreateCmd.Flags().StringP("slug", "s", "", "Slug of the bundle, unique in the organization (required)")
	bundleCreateCmd.Flags().StringP("description", "d", "", "Description of the bundle")
	_ = bundleCreateCmd.MarkFlagRequired("name")
	_ = bundleCreateCmd.MarkFlagRequired("slug")

	// Update command flags
	bundleUpdateCmd.Flags().StringP("description", "d", "", "New description for the bundle (required)")
	_ = bundleUpdateCmd.MarkFlagRequired("description")

	// Delete command flags
	bundleDeleteCmd.Flags().BoolP("yes", "y", false, "Skip confirmation prompt")
}
