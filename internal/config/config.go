// Package config manages the configuration of the Zenfra CLI: loading,
// saving and reading configuration values.
package config

import (
	"os"
	"path/filepath"

	"github.com/spf13/viper"
)

const (
	DefaultAPIURL = "https://api.zenfra.cloud"
)

func InitDefaults() {
	viper.SetDefault("api_url", DefaultAPIURL)
	// Only this variable may change the endpoint: the endpoint is the host that gets the API key.
	_ = viper.BindEnv("api_url", "ZENFRA_API_ENDPOINT")
	viper.SetDefault("output", "table")
}

func GetAPIURL() string {
	return viper.GetString("api_url")
}

func SetAPIURL(url string) error {
	viper.Set("api_url", url)
	return SaveConfig()
}

func GetOutputFormat() string {
	return viper.GetString("output")
}

func SaveConfig() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	configDir := filepath.Join(home, ".zenfra")
	if err := os.MkdirAll(configDir, 0755); err != nil { // #nosec G301 -- files that need privacy set their own mode (credentials: 0600); a stricter directory mode is a separate change
		return err
	}

	configFile := filepath.Join(configDir, "config.yaml")
	return viper.WriteConfigAs(configFile)
}

func GetConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	configDir := filepath.Join(home, ".zenfra")
	if err := os.MkdirAll(configDir, 0755); err != nil { // #nosec G301 -- files that need privacy set their own mode (credentials: 0600); a stricter directory mode is a separate change
		return "", err
	}

	return configDir, nil
}

func GetCredentialsFile() (string, error) {
	configDir, err := GetConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "credentials"), nil
}
