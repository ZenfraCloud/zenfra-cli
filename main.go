// Zenfra is the command-line interface for Zenfra. It initializes and
// executes the root command.
package main

import (
	"github.com/ZenfraCloud/zenfra-cli/cmd"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	cmd.Execute(version)
}
