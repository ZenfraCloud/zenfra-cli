// Space management commands for the Zenfra CLI.
// Provides commands to list, view, create, update and delete spaces.

package cmd

import (
	"fmt"

	"github.com/ZenfraCloud/zenfra-cli/internal/apiclient"
	"github.com/ZenfraCloud/zenfra-cli/internal/formatters"
	"github.com/ZenfraCloud/zenfra-cli/internal/utils"
	"github.com/ZenfraCloud/zenfra-cli/pkg/types"
	"github.com/spf13/cobra"
)

var spaceCmd = &cobra.Command{
	Use:   "space",
	Short: "Manage spaces",
	Long:  `Create, update, delete, list and view spaces within your organization.`,
}

var spaceListCmd = &cobra.Command{
	Use:   "list",
	Short: "List spaces (first page, at most 100)",
	Long:  `List the spaces in your organization: the first page from the API, at most 100.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		client := apiclient.New()
		spaces, err := client.ListSpaces()
		if err != nil {
			return err
		}

		if err := formatters.PrintOutput(spaces); err != nil {
			return err
		}
		noteFullPage(cmd, len(spaces), 100, "spaces")
		return nil
	},
}

var spaceGetCmd = &cobra.Command{
	Use:   "get <space-id>",
	Short: "Get space details",
	Long:  `Display detailed information about a specific space.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		spaceID := args[0]

		client := apiclient.New()
		space, err := client.GetSpaceDetails(spaceID)
		if err != nil {
			return fmt.Errorf("failed to get space details: %w", err)
		}

		return formatters.PrintOutput(space)
	},
}

var spaceCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a new space",
	Long: `Create a new space in your organization. The slug must be unique in the organization.
The parent is the ID of an existing space ('zenfra space list').`,
	RunE: func(cmd *cobra.Command, args []string) error {
		name, _ := cmd.Flags().GetString("name")
		slug, _ := cmd.Flags().GetString("slug")
		description, _ := cmd.Flags().GetString("description")
		parentID, _ := cmd.Flags().GetString("parent-id")

		if err := utils.ValidateRequired("name", name); err != nil {
			return err
		}
		if err := utils.ValidateRequired("slug", slug); err != nil {
			return err
		}
		if err := utils.ValidateRequired("parent-id", parentID); err != nil {
			return err
		}

		client := apiclient.New()
		space, err := client.CreateSpace(&types.CreateSpaceRequest{Name: name, Slug: slug, Description: description, ParentID: parentID})
		if err != nil {
			return fmt.Errorf("failed to create space: %w", err)
		}

		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Space '%s' created successfully!\n", space.Name)
		return formatters.PrintOutput(space)
	},
}

var spaceUpdateCmd = &cobra.Command{
	Use:   "update <space-id>",
	Short: "Update an existing space",
	Long: `Update an existing space's name or description. Only the flags you give
are changed; --description "" clears the description.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		req := &types.UpdateSpaceRequest{}
		if cmd.Flags().Changed("name") {
			name, _ := cmd.Flags().GetString("name")
			req.Name = &name
		}
		if cmd.Flags().Changed("description") {
			description, _ := cmd.Flags().GetString("description")
			req.Description = &description
		}
		if req.Name == nil && req.Description == nil {
			return fmt.Errorf("give --name or --description")
		}

		client := apiclient.New()
		space, err := client.UpdateSpace(args[0], req)
		if err != nil {
			return fmt.Errorf("failed to update space: %w", err)
		}

		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Space '%s' updated successfully!\n", space.Name)
		return formatters.PrintOutput(space)
	},
}

var spaceDeleteCmd = &cobra.Command{
	Use:   "delete <space-id>",
	Short: "Delete a space",
	Long:  `Delete a space from your organization. This action cannot be undone.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		spaceID := args[0]
		skipConfirmation, _ := cmd.Flags().GetBool("yes")

		// Get space details for confirmation
		client := apiclient.New()
		space, err := client.GetSpaceDetails(spaceID)
		if err != nil {
			return fmt.Errorf("failed to get space details: %w", err)
		}

		confirmed, err := utils.ConfirmAction(
			fmt.Sprintf("Are you sure you want to delete space '%s' (%s)?", space.Name, space.ID),
			skipConfirmation,
		)
		if err != nil {
			return err
		}
		if !confirmed {
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Delete operation cancelled.")
			return nil
		}

		if err := client.DeleteSpace(spaceID); err != nil {
			return fmt.Errorf("failed to delete space: %w", err)
		}

		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Space '%s' deleted successfully!\n", space.Name)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(spaceCmd)
	spaceCmd.AddCommand(spaceListCmd)
	spaceCmd.AddCommand(spaceGetCmd)
	spaceCmd.AddCommand(spaceCreateCmd)
	spaceCmd.AddCommand(spaceUpdateCmd)
	spaceCmd.AddCommand(spaceDeleteCmd)

	// Create command flags
	spaceCreateCmd.Flags().StringP("name", "n", "", "Name of the space (required)")
	spaceCreateCmd.Flags().StringP("slug", "s", "", "Slug of the space, unique in the organization (required)")
	spaceCreateCmd.Flags().StringP("description", "d", "", "Description of the space")
	spaceCreateCmd.Flags().String("parent-id", "", "ID of the parent space (required)")
	_ = spaceCreateCmd.MarkFlagRequired("name")
	_ = spaceCreateCmd.MarkFlagRequired("slug")
	_ = spaceCreateCmd.MarkFlagRequired("parent-id")

	// Update command flags
	spaceUpdateCmd.Flags().StringP("name", "n", "", "New name for the space")
	spaceUpdateCmd.Flags().StringP("description", "d", "", "New description for the space")

	// Delete command flags
	spaceDeleteCmd.Flags().BoolP("yes", "y", false, "Skip confirmation prompt")
}
