//go:build contract

// TestContractCoverage: each CLI command that calls the API has a contract test.
// The commands come from the cobra tree; the tests are read from this package's source.

package contract

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/ZenfraCloud/zenfra-cli/cmd"
	"github.com/spf13/cobra"
)

// noAPI are the commands that call no API. TestLoginStoredCredentials checks
// them inside its scenario.
var noAPI = []string{"logout", "config set", "config get"}

// runners are the cli methods that run the binary.
var runners = map[string]bool{"ok": true, "fails": true, "jsonObj": true}

func TestContractCoverage(t *testing.T) {
	commands := map[string]bool{}
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		if c.Runnable() && c.HasParent() {
			commands[strings.TrimPrefix(c.CommandPath(), c.Root().Name()+" ")] = true
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(cmd.Root())
	for _, path := range noAPI {
		if !commands[path] {
			errorf(t, "%q is in the no-API list but is not a command", path)
		}
		delete(commands, path)
	}
	tested := testedCommands(t)
	for path := range commands {
		if !tested[path] {
			errorf(t, "command %q calls the API, but no contract test runs it", path)
		}
	}
}

// testedCommands reads the Go tests of this package, in the files that this
// build compiles, and returns the command that each runner call selects: the
// first string-literal arguments of c.ok("space", "create", ...), resolved
// with cobra, give "space create" and nothing else. Other calls, and runner
// calls outside a Go test, do not count.
func testedCommands(t *testing.T) map[string]bool {
	t.Helper()
	ctx := build.Default
	ctx.BuildTags = append(ctx.BuildTags, "contract")
	pkg, err := ctx.ImportDir(".", 0)
	if err != nil || len(pkg.TestGoFiles) == 0 {
		fatalf(t, "no test files in this build: %v", err)
	}
	root := cmd.Root()
	tested := map[string]bool{}
	fset := token.NewFileSet()
	for _, name := range pkg.TestGoFiles {
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			fatalf(t, "%v", err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !isGoTest(fn) {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && runners[sel.Sel.Name] {
					var args []string
					for _, arg := range call.Args {
						lit, ok := arg.(*ast.BasicLit)
						if !ok || lit.Kind != token.STRING {
							break
						}
						s, _ := strconv.Unquote(lit.Value)
						args = append(args, s)
					}
					if c, _, err := root.Find(args); err == nil && c != root {
						tested[strings.TrimPrefix(c.CommandPath(), root.Name()+" ")] = true
					}
				}
				return true
			})
		}
	}
	return tested
}

// isGoTest is the rule of go test: func TestXxx(t *testing.T), where Xxx
// does not start with a lower-case letter.
func isGoTest(fn *ast.FuncDecl) bool {
	rest, ok := strings.CutPrefix(fn.Name.Name, "Test")
	if !ok || fn.Recv != nil || fn.Type.TypeParams != nil || fn.Type.Results != nil {
		return false
	}
	if r, _ := utf8.DecodeRuneInString(rest); rest != "" && unicode.IsLower(r) {
		return false
	}
	params := fn.Type.Params.List
	if len(params) != 1 || len(params[0].Names) > 1 {
		return false
	}
	star, ok := params[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "testing" && sel.Sel.Name == "T"
}
