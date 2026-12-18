// Unit tests for utility functions used across the CLI.
// Tests validation, confirmation prompts, and key-value parsing functionality.

package utils

import (
	"io"
	"os"
	"strings"
	"testing"
)

func TestValidateRequired(t *testing.T) {
	tests := []struct {
		name    string
		field   string
		value   string
		wantErr bool
		errMsg  string
	}{
		{
			name:    "valid non-empty value",
			field:   "name",
			value:   "test-value",
			wantErr: false,
		},
		{
			name:    "empty string",
			field:   "name",
			value:   "",
			wantErr: true,
			errMsg:  "name is required",
		},
		{
			name:    "whitespace only",
			field:   "description",
			value:   "   ",
			wantErr: true,
			errMsg:  "description is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateRequired(tt.field, tt.value)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateRequired() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if tt.wantErr && err.Error() != tt.errMsg {
				t.Errorf("ValidateRequired() error message = %v, want %v", err.Error(), tt.errMsg)
			}
		})
	}
}

func TestConfirmAction(t *testing.T) {
	tests := []struct {
		name             string
		message          string
		skipConfirmation bool
		want             bool
	}{
		{
			name:             "skip confirmation true",
			message:          "Are you sure?",
			skipConfirmation: true,
			want:             true,
		},
		{
			name:             "skip confirmation false - would require user input",
			message:          "Are you sure?",
			skipConfirmation: false,
			// Can't test interactive input in unit tests, but we can test the skip logic
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.skipConfirmation {
				got, err := ConfirmAction(tt.message, tt.skipConfirmation)
				if err != nil {
					t.Errorf("ConfirmAction() error = %v", err)
					return
				}
				if got != tt.want {
					t.Errorf("ConfirmAction() = %v, want %v", got, tt.want)
				}
			}
			// Skip testing interactive input cases as they require user interaction
		})
	}
}

// The prompt goes to stderr, so it never mixes with -o json output.
func TestConfirmActionPromptsOnStderr(t *testing.T) {
	inR, inW, _ := os.Pipe()
	outR, outW, _ := os.Pipe()
	errR, errW, _ := os.Pipe()
	origIn, origOut, origErr := os.Stdin, os.Stdout, os.Stderr
	os.Stdin, os.Stdout, os.Stderr = inR, outW, errW
	defer func() { os.Stdin, os.Stdout, os.Stderr = origIn, origOut, origErr }()

	_, _ = inW.WriteString("y\n")
	_ = inW.Close()
	ok, err := ConfirmAction("Delete it?", false)
	_ = outW.Close()
	_ = errW.Close()
	stdout, _ := io.ReadAll(outR)
	stderr, _ := io.ReadAll(errR)

	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if len(stdout) != 0 || !strings.Contains(string(stderr), "Delete it? (y/N)") {
		t.Errorf("stdout %q, stderr %q: want the prompt on stderr only", stdout, stderr)
	}
}
