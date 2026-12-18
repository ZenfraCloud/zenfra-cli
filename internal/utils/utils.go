// Package utils holds functions that several commands use, such as
// confirmation prompts and validation.
package utils

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

// ConfirmAction prompts the user for confirmation before proceeding with a potentially destructive action
func ConfirmAction(message string, skipConfirmation bool) (bool, error) {
	if skipConfirmation {
		return true, nil
	}

	_, _ = fmt.Fprintf(os.Stderr, "%s (y/N): ", message)
	reader := bufio.NewReader(os.Stdin)
	response, err := reader.ReadString('\n')
	if err != nil {
		return false, fmt.Errorf("failed to read input: %w", err)
	}

	response = strings.TrimSpace(strings.ToLower(response))
	return response == "y" || response == "yes", nil
}

// ValidateRequired checks if required fields are provided
func ValidateRequired(fieldName, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s is required", fieldName)
	}
	return nil
}

// GetInput prompts for user input with a message
func GetInput(prompt string) (string, error) {
	fmt.Print(prompt)
	reader := bufio.NewReader(os.Stdin)
	input, err := reader.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("failed to read input: %w", err)
	}
	return strings.TrimSpace(input), nil
}

// CopyToWriter copies data from source to destination writer (for streaming)
func CopyToWriter(dst io.Writer, src io.Reader) error {
	_, err := io.Copy(dst, src)
	return err
}
