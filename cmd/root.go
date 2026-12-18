// Package cmd defines the Zenfra CLI commands: the root command with its
// global flags, and the command hierarchy under it.
package cmd

import (
	"fmt"
	"os"

	"github.com/ZenfraCloud/zenfra-cli/internal/apiclient"
	"github.com/ZenfraCloud/zenfra-cli/internal/config"
	"github.com/ZenfraCloud/zenfra-cli/internal/formatters"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var cfgFile string

var rootCmd = &cobra.Command{
	Use:   "zenfra",
	Short: "A CLI for managing Zenfra Infrastructure as Code resources",
	Long: `Zenfra CLI is a command-line interface for interacting with the Zenfra
Infrastructure as Code platform. It allows you to manage spaces, stacks,
configuration bundles, runs, and more.`,
}

// Root returns the root command; the contract coverage test walks its tree.
func Root() *cobra.Command { return rootCmd }

func Execute(version string) {
	rootCmd.Version = version
	apiclient.Version = version
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

// noteFullPage tells on stderr that a list can be incomplete: the CLI reads
// only the first page, and pageSize is the API's default page for that list.
func noteFullPage(cmd *cobra.Command, n, pageSize int, items string) {
	if n >= pageSize {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Note: the API sends at most %d %s in one page, so this list can be incomplete. "+
			"The CLI has no paging; use the web app or the API to see more.\n", pageSize, items)
	}
}

func init() {
	cobra.OnInitialize(initConfig)
	// Runs after initConfig, so a config-file output value is checked too.
	rootCmd.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		return formatters.CheckOutputFormat()
	}

	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.zenfra/config.yaml)")
	rootCmd.PersistentFlags().StringP("output", "o", "table", "output format (table, json, yaml)")

	_ = viper.BindPFlag("output", rootCmd.PersistentFlags().Lookup("output"))
}

func initConfig() {
	if cfgFile != "" {
		viper.SetConfigFile(cfgFile)
	} else {
		home, err := os.UserHomeDir()
		cobra.CheckErr(err)

		configDir := fmt.Sprintf("%s/.zenfra", home)
		if err := os.MkdirAll(configDir, 0755); err != nil { // #nosec G301 -- files that need privacy set their own mode (credentials: 0600); a stricter directory mode is a separate change
			cobra.CheckErr(err)
		}

		viper.AddConfigPath(configDir)
		viper.SetConfigType("yaml")
		viper.SetConfigName("config")
	}

	_ = viper.ReadInConfig()

	config.InitDefaults()
}
