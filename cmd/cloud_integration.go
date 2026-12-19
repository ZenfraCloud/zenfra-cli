// Cloud integration commands for the Zenfra CLI: list the cloud integrations
// and their attachments, and attach them to stacks and detach them.

package cmd

import (
	"fmt"
	"strings"

	"github.com/ZenfraCloud/zenfra-cli/internal/apiclient"
	"github.com/ZenfraCloud/zenfra-cli/internal/formatters"
	"github.com/spf13/cobra"
)

// attachmentSelection is how a run chooses among the attachments of its stack.
const attachmentSelection = `For each phase, a run uses the oldest attachment of its stack that has the
needed permission: Read for the plan phase, Write for the apply phase. When
the integration of that attachment is not active, the phase fails; Zenfra
does not try the next attachment. A new attachment does not replace an older
one. So with more than one attachment, the plan phase and the apply phase can
use different integrations and different roles: with an older read-only
attachment of integration A and a newer read and write attachment of
integration B, the plan phase uses A and the apply phase uses B.`

// notBlank refuses an empty or all-space value before any request.
func notBlank(what, v string) error {
	if strings.TrimSpace(v) == "" {
		return fmt.Errorf("%s must not be blank", what)
	}
	return nil
}

var cloudIntegrationCmd = &cobra.Command{
	Use:   "cloud-integration",
	Short: "Manage cloud integration attachments",
	Long: `Attach the cloud integrations of your organization to stacks, detach them,
and list them. A run of a stack gets cloud credentials from an attached
integration. Set up the integration and its trust policy in the web app.

  zenfra cloud-integration list [--space-id <space-id>]
  zenfra cloud-integration list-attachments <integration-id>
  zenfra cloud-integration attach <integration-id> --stack-id <stack-id> --permission <read|write>
  zenfra cloud-integration detach <integration-id> --stack-id <stack-id>`,
}

var cloudIntegrationListCmd = &cobra.Command{
	Use:   "list",
	Short: "List cloud integrations",
	Long: `List the cloud integrations of your organization. With --space-id, list
only the integrations in scope for a stack in that space: those of that
space and of its parent spaces. The list includes inactive integrations;
only an active one can be attached.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		spaceID := flagValue(cmd, "space-id")
		// A blank value is an error, not the organization-wide list.
		if cmd.Flags().Changed("space-id") {
			if err := notBlank("--space-id", spaceID); err != nil {
				return err
			}
		}
		integrations, err := apiclient.New().ListCloudIntegrations(spaceID)
		if err != nil {
			return fmt.Errorf("failed to list cloud integrations: %w", err)
		}
		return formatters.PrintOutput(integrations)
	},
}

var cloudIntegrationListAttachmentsCmd = &cobra.Command{
	Use:   "list-attachments <integration-id>",
	Short: "List the stacks a cloud integration is attached to",
	Long: `List the attachments of a cloud integration: the stack, the Read and Write
permissions, and the external ID of each phase. The list of an integration
that does not exist is empty. A stack delete also tries to remove the
attachments of the stack; when that fails, the API only logs it, so the list
can show an attachment of a deleted stack.

` + attachmentSelection,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := notBlank("integration ID", args[0]); err != nil {
			return err
		}
		attachments, err := apiclient.New().ListCloudAttachments(args[0])
		if err != nil {
			return fmt.Errorf("failed to list attachments: %w", err)
		}
		return formatters.PrintOutput(attachments)
	},
}

func init() {
	rootCmd.AddCommand(cloudIntegrationCmd)
	cloudIntegrationCmd.AddCommand(cloudIntegrationListCmd, cloudIntegrationListAttachmentsCmd)
	cloudIntegrationListCmd.Flags().String("space-id", "", "List only the integrations in scope for a stack in this space")
}
