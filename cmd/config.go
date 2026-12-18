// Configuration management commands for the Zenfra CLI.
// Provides commands to set and get configuration values.

package cmd

import (
	"fmt"

	"github.com/ZenfraCloud/zenfra-cli/internal/config"
	"github.com/spf13/cobra"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage CLI configuration",
	Long:  `Configure the Zenfra CLI settings such as API endpoint URL.`,
}

var configSetCmd = &cobra.Command{
	Use:   "set <key> <value>",
	Short: "Set a configuration value",
	Long:  `Set a configuration value. Currently supported: api_url`,
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		key := args[0]
		value := args[1]

		switch key {
		case "api_url":
			if err := config.SetAPIURL(value); err != nil {
				return fmt.Errorf("failed to set API URL: %w", err)
			}
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "API URL set to: %s\n", value)
		default:
			return fmt.Errorf("unknown configuration key: %s", key)
		}

		return nil
	},
}

var configGetCmd = &cobra.Command{
	Use:   "get <key>",
	Short: "Get a configuration value",
	Long:  `Get a configuration value. Currently supported: api_url`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		key := args[0]

		switch key {
		case "api_url":
			fmt.Println(config.GetAPIURL())
		default:
			return fmt.Errorf("unknown configuration key: %s", key)
		}

		return nil
	},
}

func init() {
	rootCmd.AddCommand(configCmd)
	configCmd.AddCommand(configSetCmd)
	configCmd.AddCommand(configGetCmd)
}
