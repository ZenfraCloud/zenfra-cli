// VCS integration commands for the Zenfra CLI: read what a stack with a vcs
// source needs.

package cmd

import (
	"fmt"

	"github.com/ZenfraCloud/zenfra-cli/internal/apiclient"
	"github.com/ZenfraCloud/zenfra-cli/internal/formatters"
	"github.com/spf13/cobra"
)

var vcsIntegrationCmd = &cobra.Command{
	Use:   "vcs-integration",
	Short: "Read VCS integrations",
	Long:  `Read the VCS integrations of your organization, for a stack whose source is a repository of one.`,
}

var vcsIntegrationListRepositoriesCmd = &cobra.Command{
	Use:   "list-repositories <integration-id>",
	Short: "List the repositories of a VCS integration",
	Long: `List the repositories of a VCS integration, with the repository ID that
'zenfra stack create --vcs-repository-id' needs. A stack can use only an
enabled repository. 'zenfra stack get' of a stack that uses the integration
shows its integration ID and provider.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		repos, err := apiclient.New().ListVCSRepositories(args[0])
		if err != nil {
			return fmt.Errorf("failed to list repositories: %w", err)
		}
		return formatters.PrintOutput(repos)
	},
}

func init() {
	rootCmd.AddCommand(vcsIntegrationCmd)
	vcsIntegrationCmd.AddCommand(vcsIntegrationListRepositoriesCmd)
}
