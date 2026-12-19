// Cloud integration commands for the Zenfra CLI: list the cloud integrations
// and their attachments, and attach them to stacks and detach them.

package cmd

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/ZenfraCloud/zenfra-cli/internal/apiclient"
	"github.com/ZenfraCloud/zenfra-cli/internal/formatters"
	"github.com/ZenfraCloud/zenfra-cli/pkg/types"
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

// permissionValues explains --permission, in the help and in the error for a
// missing or wrong value.
const permissionValues = `  read   Credentials for the plan phase.
  write  Credentials for the plan phase and for the apply phase, where applies,
         destroys and tasks change infrastructure.
The permission selects the phase and its external ID; the IAM permissions of
the role decide what the credentials can do.`

// attachPermission maps a permission to the read and write of the attach
// request. Exact values only: no trimming, no case folding, no default. The
// CLI never makes a write-only attachment: it cannot plan.
func attachPermission(flag, permission string) (read, write bool, err error) {
	switch permission {
	case "read":
		return true, false, nil
	case "write":
		return true, true, nil
	}
	return false, false, fmt.Errorf("%s must be read or write; it has no default:\n%s", flag, permissionValues)
}

// attachConfirmed attaches the integration to the stack and checks the answer:
// a 201 that decodes is not enough, as Go decodes null and {} without an
// error. IDs are compared by value: the API accepts upper-case hex and
// answers in lower case. A mismatch names the field, never the value the
// server sent: it can hold the key, and the key is redacted only from API errors.
func attachConfirmed(client *apiclient.Client, integrationID, stackID string, read, write bool) (*types.CloudAttachment, error) {
	att, err := client.AttachCloudIntegration(integrationID,
		&types.AttachCloudIntegrationRequest{StackID: stackID, Read: read, Write: write})
	if err != nil {
		return nil, err
	}
	switch {
	case !objectID(att.ID):
		return nil, errors.New("the answer has no valid attachment ID")
	case !strings.EqualFold(att.IntegrationID, integrationID):
		return nil, errors.New("the answer names another integration")
	case !strings.EqualFold(att.StackID, stackID):
		return nil, errors.New("the answer names another stack")
	case att.Read == nil || att.Write == nil:
		return nil, errors.New("the answer does not give both read and write")
	case *att.Read != read || *att.Write != write:
		return nil, fmt.Errorf("the answer grants Read %t, Write %t", *att.Read, *att.Write)
	}
	return att, nil
}

// attachFailure is the cause of a failed or unconfirmed attach, with a hint
// for a 404 not_found only (chosen by the code, never by the text), then the
// steps: look first, then attach with the same permission. The attachment
// can be saved before an error, and a 409 is no proof of the requested grant,
// so the steps are the same for every failure.
func attachFailure(err error, integrationID, stackID, spaceID, permission string, read, write bool) string {
	cause := err.Error()
	var apiErr *apiclient.APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound && apiErr.Code == "not_found" {
		cause += fmt.Sprintf(". The integration does not exist, or it is not in the space of the stack "+
			"or a parent space of it. 'zenfra cloud-integration list --space-id %s' lists the integrations "+
			"in scope for the stack (only an active one can be attached)", spaceID)
	}
	return fmt.Sprintf(`%[1]s
An attachment can exist although the attach failed. Check before you attach again:
  1. Run: zenfra cloud-integration list-attachments %[2]s
  2. Find stack %[3]s in that list and compare its Read and Write
     with the requested Read %[5]t, Write %[6]t:
     - equal: the attachment is there;
     - different: it is another grant; detach it and attach again if you
       want the requested one;
     - the list fails, or Read or Write is empty: stop, the grant could not
       be verified.
  3. Only if the list works and does not have stack %[3]s,
     fix the cause above, then run:
     zenfra cloud-integration attach %[2]s --stack-id %[3]s --permission %[4]s`,
		cause, integrationID, stackID, permission, read, write)
}

// integrationInScope checks, before stack create sends the stack, that the
// integration is in scope for a stack in the space (that space and its
// parents) and active. It cannot promise that the attach or the cloud access
// works. A status the CLI does not know is not repeated: it comes from the server.
func integrationInScope(client *apiclient.Client, integrationID, spaceID string) error {
	refused := func(format string, a ...any) error {
		return fmt.Errorf(format+"; the stack was not created. 'zenfra cloud-integration list --space-id %s' "+
			"lists the integrations in scope for a stack in that space (only an active one can be attached)",
			append(a, spaceID)...)
	}
	integrations, err := client.ListCloudIntegrations(spaceID)
	if err != nil {
		return refused("failed to check cloud integration %s: %s", integrationID, err)
	}
	for _, it := range integrations {
		if !strings.EqualFold(it.ID, integrationID) {
			continue
		}
		switch it.Status {
		case "active":
			return nil
		case "disabled", "error":
			return refused("cloud integration %s is %s, not active, so it cannot be attached", integrationID, it.Status)
		}
		return refused("cloud integration %s is not active, so it cannot be attached", integrationID)
	}
	return refused("cloud integration %s not found, or not in space %s or a parent space of it", integrationID, spaceID)
}

// objectID reports whether id is an ID as the API gives it: 24 hex
// characters. A server-supplied ID is checked before it is used or printed.
func objectID(id string) bool {
	_, err := hex.DecodeString(id)
	return len(id) == 24 && err == nil
}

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
integration. Create the integration in the Zenfra web app. Copy the policy
from its Trust Policy tab and apply it to the IAM role in AWS.

  zenfra cloud-integration list [--space-id <space-id>]
  zenfra cloud-integration list-attachments <integration-id>
  zenfra cloud-integration attach <integration-id> --stack-id <stack-id> --permission <read|write>
  zenfra cloud-integration detach <integration-id> --stack-id <stack-id>

'zenfra stack create --cloud-integration-id' creates a stack and attaches an
integration in one command.`,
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

var cloudIntegrationAttachCmd = &cobra.Command{
	Use:   "attach <integration-id>",
	Short: "Attach a cloud integration to a stack",
	Long: `Attach a cloud integration to a stack, so that the runs of the stack get
cloud credentials from it. This needs an API key with the Admin role.
--permission has no default:
` + permissionValues + `

To change the permission later, detach and attach again; that can change
which attachment a phase uses.

` + attachmentSelection + `

When the attach fails or its answer cannot be confirmed, the command exits
with status 1, prints nothing on stdout, and tells how to check the
attachments before you attach again.`,
	Args: cobra.ExactArgs(1),
	// PreRunE runs before Cobra's required-flag check, so a missing and a
	// wrong --permission get the same message.
	PreRunE: func(cmd *cobra.Command, args []string) error {
		if err := notBlank("integration ID", args[0]); err != nil {
			return err
		}
		if err := notBlank("--stack-id", flagValue(cmd, "stack-id")); err != nil {
			return err
		}
		_, _, err := attachPermission("--permission", flagValue(cmd, "permission"))
		return err
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		integrationID, stackID, permission := args[0], flagValue(cmd, "stack-id"), flagValue(cmd, "permission")
		read, write, _ := attachPermission("--permission", permission)
		att, err := attachConfirmed(apiclient.New(), integrationID, stackID, read, write)
		if err != nil {
			cmd.SilenceUsage = true
			return fmt.Errorf("the attach of cloud integration %s to stack %s failed or could not be confirmed: %s",
				integrationID, stackID, attachFailure(err, integrationID, stackID, "<the stack's space ID>", permission, read, write))
		}
		return formatters.PrintOutput(att)
	},
}

var cloudIntegrationDetachCmd = &cobra.Command{
	Use:   "detach <integration-id>",
	Short: "Detach a cloud integration from a stack",
	Long: `Detach a cloud integration from a stack: the command finds the attachment
of the integration to the stack and deletes it, without a confirmation
prompt. This needs an API key with the Admin role.`,
	Args: cobra.ExactArgs(1),
	PreRunE: func(cmd *cobra.Command, args []string) error {
		if err := notBlank("integration ID", args[0]); err != nil {
			return err
		}
		return notBlank("--stack-id", flagValue(cmd, "stack-id"))
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		integrationID, stackID := args[0], flagValue(cmd, "stack-id")
		client := apiclient.New()
		attachments, err := client.ListCloudAttachments(integrationID)
		if err != nil {
			return fmt.Errorf("failed to list attachments: %w", err)
		}
		// The API keeps one attachment for each integration and stack.
		for _, att := range attachments {
			if !strings.EqualFold(att.StackID, stackID) {
				continue
			}
			if err := client.DetachCloudIntegration(integrationID, att.ID); err != nil {
				return fmt.Errorf("failed to detach cloud integration: %w", err)
			}
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Cloud integration %s detached from stack %s\n", integrationID, stackID)
			return nil
		}
		return fmt.Errorf("no attachment of integration %s to stack %s", integrationID, stackID)
	},
}

func init() {
	rootCmd.AddCommand(cloudIntegrationCmd)
	cloudIntegrationCmd.AddCommand(cloudIntegrationListCmd, cloudIntegrationListAttachmentsCmd,
		cloudIntegrationAttachCmd, cloudIntegrationDetachCmd)
	cloudIntegrationListCmd.Flags().String("space-id", "", "List only the integrations in scope for a stack in this space")

	cloudIntegrationAttachCmd.Flags().String("stack-id", "", "Stack to attach the integration to (required)")
	cloudIntegrationAttachCmd.Flags().String("permission", "", "read or write (required; no default)")
	// Checked in PreRunE; marked for the help.
	_ = cloudIntegrationAttachCmd.MarkFlagRequired("stack-id")
	_ = cloudIntegrationAttachCmd.MarkFlagRequired("permission")

	cloudIntegrationDetachCmd.Flags().String("stack-id", "", "Stack to detach the integration from (required)")
	_ = cloudIntegrationDetachCmd.MarkFlagRequired("stack-id")
}
