// Authentication commands for the Zenfra CLI.
// Provides login (API key), logout, and whoami commands.

package cmd

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/ZenfraCloud/zenfra-cli/internal/apiclient"
	"github.com/ZenfraCloud/zenfra-cli/internal/auth"
	"github.com/ZenfraCloud/zenfra-cli/internal/config"
	"github.com/ZenfraCloud/zenfra-cli/internal/formatters"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// readKey reads the API key from a hidden prompt on the terminal; tests replace it.
var readKey = func(cmd *cobra.Command) (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", errors.New("no API key: use --token, set ZENFRA_API_TOKEN, or run 'zenfra login' in a terminal")
	}
	_, _ = fmt.Fprint(cmd.ErrOrStderr(), "API key: ")
	key, err := term.ReadPassword(fd)
	_, _ = fmt.Fprintln(cmd.ErrOrStderr())
	if err != nil {
		return "", fmt.Errorf("failed to read the API key: %w", err)
	}
	return string(key), nil
}

var loginCmd = &cobra.Command{
	Use:   "login",
	Short: "Log in with a Zenfra API key",
	Long: `Log in with a Zenfra API key.

An organization Admin creates API keys in the Zenfra web app under
Organization > API Keys (Create API Token). A key acts as the user who created
it, within the key's role: do not give your key to a different person.

zenfra login takes the key from --token, else from ZENFRA_API_TOKEN, else from a
hidden prompt. It checks the key with the API endpoint (config api_url, or
ZENFRA_API_ENDPOINT) and only then stores it in ~/.zenfra/credentials together
with that endpoint. The stored key is sent to no other endpoint, and never over
plain HTTP except to localhost. The file has mode 0600; on Windows it has the
access rules of your user profile folder.

Other commands use ZENFRA_API_TOKEN when it is set, else the stored key.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		flagKey, _ := cmd.Flags().GetString("token")
		key := strings.TrimSpace(flagKey)
		if key == "" {
			key = strings.TrimSpace(os.Getenv(auth.TokenEnv))
		}
		if key == "" {
			prompted, err := readKey(cmd)
			if err != nil {
				return err
			}
			key = strings.TrimSpace(prompted)
		}
		if err := auth.ValidateTokenFormat(key); err != nil {
			return err
		}

		endpoint, err := url.Parse(config.GetAPIURL())
		if err != nil {
			return fmt.Errorf("invalid API endpoint: %w", err)
		}

		// Check the candidate key alone; the stored file changes only after the check passes.
		user, err := apiclient.NewWithToken(key).GetMe()
		if err != nil {
			return fmt.Errorf("the API key check failed: %w", err)
		}

		creds := &auth.Credentials{AccessToken: key, TokenType: "Bearer", Endpoint: auth.Origin(endpoint)}
		if err := auth.StoreCredentials(creds); err != nil {
			return fmt.Errorf("failed to store credentials: %w", err)
		}

		org := user.OrganizationID
		if user.Organization != nil && user.Organization.Name != "" {
			org = user.Organization.Name
		}
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Logged in as %s (%s)\n", user.Email, org)
		return nil
	},
}

var logoutCmd = &cobra.Command{
	Use:   "logout",
	Short: "Remove the stored API key",
	Long:  `Remove the stored API key (~/.zenfra/credentials). A key in ZENFRA_API_TOKEN stays active until you unset it.`,
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := auth.ClearCredentials(); err != nil {
			return fmt.Errorf("failed to logout: %w", err)
		}

		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Logged out: the stored API key is removed.")
		if strings.TrimSpace(os.Getenv(auth.TokenEnv)) != "" {
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "ZENFRA_API_TOKEN is still set: commands use that key until you unset it.")
		}
		return nil
	},
}

var whoamiCmd = &cobra.Command{
	Use:   "whoami",
	Short: "Display current user information",
	Long:  `Show the user and organization of the API key in use.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		user, err := apiclient.New().GetMe()
		if err != nil {
			return err
		}
		return formatters.PrintOutput(user)
	},
}

func init() {
	rootCmd.AddCommand(loginCmd)
	rootCmd.AddCommand(logoutCmd)
	rootCmd.AddCommand(whoamiCmd)

	loginCmd.Flags().String("token", "", "API key (zenfra_...); this puts the key in your shell history, so prefer the prompt or ZENFRA_API_TOKEN")
}
