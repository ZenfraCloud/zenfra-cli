// Organization management commands for the Zenfra CLI.
// Provides commands to view current organization details.

package cmd

import (
	"github.com/ZenfraCloud/zenfra-cli/internal/apiclient"
	"github.com/ZenfraCloud/zenfra-cli/internal/formatters"
	"github.com/spf13/cobra"
)

var organizationCmd = &cobra.Command{
	Use:   "organization",
	Short: "Manage organization",
	Long:  `View and manage organization information.`,
}

var organizationCurrentCmd = &cobra.Command{
	Use:   "current",
	Short: "Show current organization details",
	Long:  `Display information about the current organization.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		client := apiclient.New()
		org, err := client.GetOrganizationDetails()
		if err != nil {
			return err
		}

		return formatters.PrintOutput(org)
	},
}

func init() {
	rootCmd.AddCommand(organizationCmd)
	organizationCmd.AddCommand(organizationCurrentCmd)
}
