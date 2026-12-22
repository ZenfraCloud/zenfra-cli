# Zenfra CLI

A command-line interface for the Zenfra Infrastructure as Code platform.

## Overview

The Zenfra CLI manages spaces, stacks, configuration bundles, runs and worker
pools through the Zenfra API (`https://api.zenfra.cloud`).

## Installation

### Pre-built Binaries
Each [release](https://github.com/ZenfraCloud/zenfra-cli/releases) has one
binary for each platform and `checksums.txt` with their SHA-256 checksums.
The commands below download the latest release, check the binary against
`checksums.txt`, install it as `zenfra` and show its version.

<!-- install:start -->
The binaries have no publisher signature. If you download one with a
browser, macOS or Windows can warn you or block it when you open it. curl
does not set the macOS quarantine flag on the files that it downloads.

`uname -m` shows the architecture: `x86_64` is amd64, `arm64` or `aarch64` is
arm64. Each block stops at the first command that fails.

#### Linux (amd64)
```bash
curl -fLO https://github.com/ZenfraCloud/zenfra-cli/releases/latest/download/zenfra-linux-amd64 &&
  curl -fLO https://github.com/ZenfraCloud/zenfra-cli/releases/latest/download/checksums.txt &&
  grep ' zenfra-linux-amd64$' checksums.txt | sha256sum -c &&
  sudo install -m 0755 zenfra-linux-amd64 /usr/local/bin/zenfra &&
  zenfra --version
```

#### Linux (arm64)
```bash
curl -fLO https://github.com/ZenfraCloud/zenfra-cli/releases/latest/download/zenfra-linux-arm64 &&
  curl -fLO https://github.com/ZenfraCloud/zenfra-cli/releases/latest/download/checksums.txt &&
  grep ' zenfra-linux-arm64$' checksums.txt | sha256sum -c &&
  sudo install -m 0755 zenfra-linux-arm64 /usr/local/bin/zenfra &&
  zenfra --version
```

#### macOS (Apple silicon)
```bash
curl -fLO https://github.com/ZenfraCloud/zenfra-cli/releases/latest/download/zenfra-darwin-arm64 &&
  curl -fLO https://github.com/ZenfraCloud/zenfra-cli/releases/latest/download/checksums.txt &&
  grep ' zenfra-darwin-arm64$' checksums.txt | shasum -a 256 -c &&
  sudo mkdir -p /usr/local/bin &&
  sudo install -m 0755 zenfra-darwin-arm64 /usr/local/bin/zenfra &&
  zenfra --version
```

#### macOS (Intel)
```bash
curl -fLO https://github.com/ZenfraCloud/zenfra-cli/releases/latest/download/zenfra-darwin-amd64 &&
  curl -fLO https://github.com/ZenfraCloud/zenfra-cli/releases/latest/download/checksums.txt &&
  grep ' zenfra-darwin-amd64$' checksums.txt | shasum -a 256 -c &&
  sudo mkdir -p /usr/local/bin &&
  sudo install -m 0755 zenfra-darwin-amd64 /usr/local/bin/zenfra &&
  zenfra --version
```

#### Windows (amd64)
In PowerShell:
```powershell
& {
  curl.exe -fLO https://github.com/ZenfraCloud/zenfra-cli/releases/latest/download/zenfra-windows-amd64.exe
  if ($LASTEXITCODE -ne 0) { throw 'Download failed' }
  curl.exe -fLO https://github.com/ZenfraCloud/zenfra-cli/releases/latest/download/checksums.txt
  if ($LASTEXITCODE -ne 0) { throw 'Download failed' }
  $entry = @(Select-String -Path checksums.txt -Pattern ' zenfra-windows-amd64\.exe$')
  if ($entry.Count -ne 1) { throw 'No checksum for zenfra-windows-amd64.exe' }
  $hash = (Get-FileHash zenfra-windows-amd64.exe -Algorithm SHA256).Hash
  if ($hash -ne $entry[0].Line.Split(' ')[0]) { throw 'Checksum mismatch' }
  Move-Item -Force -ErrorAction Stop zenfra-windows-amd64.exe zenfra.exe
  .\zenfra.exe --version
}
```
Then move `zenfra.exe` to a folder in your `PATH`.
<!-- install:end -->

### From Source
```bash
git clone https://github.com/ZenfraCloud/zenfra-cli.git
cd zenfra-cli
make build
```

## Quick Start

1. **Get an API key.** An organization Admin creates API keys in the Zenfra
   web app under Organization > API Keys. A key acts as the user who created
   it, within the key's role. Do not give your API key to a different person.

2. **Log in**:
   ```bash
   zenfra login                 # hidden prompt for the key
   zenfra login --token zenfra_...   # puts the key in your shell history
   ```
   `zenfra login` takes the key from `--token`, else from `ZENFRA_API_TOKEN`,
   else from the prompt. It checks the key with the API, then stores it.

3. **Check your status**:
   ```bash
   zenfra whoami
   ```

In CI, set `ZENFRA_API_TOKEN` instead of `zenfra login`. Every command uses
`ZENFRA_API_TOKEN` when it is set, else the stored key.

## Commands

Syntax: `<...>` is a value that you give, `<a|b>` is one of these values,
`[...]` is optional, and `...` after a flag means you can give it again.

```text
# Account
zenfra login
zenfra logout
zenfra whoami
zenfra organization current

# Spaces (the API needs a parent space for each new space)
zenfra space list
zenfra space get <space-id>
zenfra space create --name <name> --slug <slug> --parent-id <space-id> [--description <text>]
zenfra space update <space-id> [--name <name>] [--description <text>]
zenfra space delete <space-id> [--yes]

# Stacks
zenfra stack list [--space-id <space-id>]
zenfra stack get <stack-id>
zenfra stack list-bundles <stack-id>
zenfra stack create --state-mode <managed|external> --name <name> --space-id <space-id>
                    --engine <terraform|opentofu> --engine-version <version>
                    (--git-repository <https-url> |
                     --vcs-provider <provider> --vcs-integration-id <id> --vcs-repository-id <id>)
                    [--git-branch <branch>] [--git-path <dir>] [--slug <slug>] [--worker-pool-id <pool-id>]
                    [--cloud-integration-id <integration-id> --cloud-integration-permission <read|write>]
zenfra stack update <stack-id> [--name <name>] [--worker-pool-id <pool-id>]
                    [--git-repository <https-url> |
                     --vcs-provider <provider> --vcs-integration-id <id> --vcs-repository-id <id>]
                    [--git-branch <branch>] [--git-path <dir>]
zenfra stack delete <stack-id> [--yes]
zenfra stack attach-bundle <stack-id> --bundle-id <bundle-id>
zenfra stack detach-bundle <stack-id> --bundle-id <bundle-id>

# VCS integrations (the repository IDs for a stack source)
zenfra vcs-integration list-repositories <integration-id>

# Cloud integrations
zenfra cloud-integration list [--space-id <space-id>]
zenfra cloud-integration list-attachments <integration-id>
zenfra cloud-integration attach <integration-id> --stack-id <stack-id> --permission <read|write>
zenfra cloud-integration detach <integration-id> --stack-id <stack-id>

# Configuration bundles (edit the bundle content in the web app)
zenfra bundle list
zenfra bundle get <bundle-id>
zenfra bundle create --name <name> --slug <slug> [--description <text>]
zenfra bundle update <bundle-id> --description <text>
zenfra bundle delete <bundle-id> [--yes]

# Runs
zenfra run list [--stack-id <stack-id>]
zenfra run get <run-id>
zenfra run logs <run-id>
zenfra run create --stack-id <stack-id> --type <TRACKED|PROPOSED|DESTROY|TASK> [--variable <KEY=VALUE>]...
zenfra run approve <run-id>        (alias: zenfra run confirm <run-id>)
zenfra run cancel <run-id> [--yes]

# Worker pools
zenfra worker-pool list
zenfra worker-pool get <pool-id>
zenfra worker-pool create --name <name>
zenfra worker-pool update <pool-id> [--name <name>] [--active=false]
zenfra worker-pool delete <pool-id> [--yes]

# Local configuration
zenfra config set api_url <url>
zenfra config get api_url
```

- Run types: `TRACKED`, `PROPOSED` (alias `PLAN`), `DESTROY` and `TASK`.
  `TASK` is reserved: custom task commands are not supported yet.
  `run create --type DESTROY` submits a destroy run with no confirmation
  prompt. A destroy run plans first and waits at `AWAITING_APPROVAL`; nothing
  is destroyed until it is approved. A destroy with nothing to destroy
  finishes without approval.
- `stack create --state-mode` says who owns the Terraform state. It has no
  default. `managed`: Zenfra stores and locks the state, and the code
  declares no backend block. `external`: the code declares its own
  `backend "s3"` block, and Zenfra never reads or writes the state. The mode
  cannot be changed after the stack is created: to use the other mode,
  create a new stack; Zenfra does not move existing state to it. `stack get`
  shows the mode.
- After the create, `stack create` checks the mode that the API reports. When
  it is not the requested mode, the command exits with status 1 and prints
  nothing on stdout; stderr gives the stack ID and tells you not to run the
  stack. A script checks the exit status of `stack create` before it reads
  its output.
- A stack created without `--worker-pool-id` has no worker pool. Public pool
  execution is turned on in the web app only.
- A stack's source is a Git repository URL or a repository of a VCS
  integration. `stack get` of a stack that uses the integration shows its
  provider and integration ID; `vcs-integration list-repositories` shows the
  repository IDs. `stack create` uses the branch `main` and the repository
  root unless you give `--git-branch` and `--git-path`; `stack update` keeps
  the branch and path you do not give. A `stack update` that changes only the
  source needs an API key with at least the Write role; `stack create` and a
  `stack update` with `--name` or `--worker-pool-id` need the Admin role.
- A cloud integration gives the runs of a stack cloud credentials when it is
  attached to the stack. Create the integration in the Zenfra web app. Copy
  the policy from its Trust Policy tab and apply it to the IAM role in AWS.
  `cloud-integration list --space-id <space-id>` lists the
  integrations in scope for a stack in that space: those of that space and
  of its parent spaces, inactive ones included. Only an active integration
  can be attached. `cloud-integration list-attachments` shows the stacks of
  an integration with Read, Write and the external ID of each phase.
- `cloud-integration attach --permission` and `stack create
  --cloud-integration-permission` have no default and take exactly `read` or
  `write`. `read` gives credentials to the plan phase. `write` gives them to
  the plan phase and to the apply phase, where applies, destroys and tasks
  change infrastructure. The permission selects the phase and its external
  ID; the IAM permissions of the role decide what the credentials can do.
  The CLI never makes a write-only attachment. To change the permission,
  detach and attach again.
- For each phase, a run uses the oldest attachment of its stack that has the
  needed permission: Read for the plan phase, Write for the apply phase. When
  the integration of that attachment is not active, the phase fails; Zenfra
  does not try the next attachment. A new attachment does not replace an
  older one, so with more than one attachment the plan phase and the apply
  phase can use different integrations and different roles.
- `stack create --cloud-integration-id` checks the integration before it
  creates the stack: the integration must be in scope for the space and
  active. When the create itself cannot be confirmed, nothing is attached.
  The integration is attached after the create. When the attach fails or its
  answer cannot be confirmed, the stack stays: the command exits with status
  1 and prints nothing on stdout. The attachment can be saved all the same,
  so check `cloud-integration list-attachments` first. If the stack is
  listed, compare its Read and Write with the requested permission before
  you change anything. Attach again with the same permission only if the
  list works and the stack is not in it. `cloud-integration attach` fails in
  the same way. A script checks the exit status before it reads the output.
- `cloud-integration attach`, `cloud-integration detach` and `stack create`
  need an API key with the Admin role; `cloud-integration list` and
  `list-attachments` need at least the Read role.
- `run approve` records your approval of a `TRACKED` or `DESTROY` run. When
  the run needs more approvals, the CLI shows "approval N of M recorded" and
  the run keeps waiting. Approving a destroy run destroys the resources its
  plan lists.
- `space list`, `stack list`, `run list` and `bundle list` show only the first
  page that the API returns: at most 100 spaces or stacks, 20 runs or 50
  bundles. There are no paging flags yet. When a list is that long, a note on
  stderr says that it can be incomplete.
- `worker-pool create` prints the pool's API key once, on stdout. Store it
  then: the API does not show it again.

### Changed and removed flags and commands
- Login takes an API key; email and password login was removed.
- `run confirm` is now `run approve` (`confirm` stays as an alias).
- `space create` needs `--slug` and `--parent-id`; `bundle create` needs
  `--slug`; `stack create` needs `--engine` and `--engine-version`.
- From v0.2.0, `stack create` needs `--state-mode` (`managed` or `external`).
- Removed: `run plan-output`, `run download-artifact`, `run create --git-ref`,
  bundle `--type`, `--env` and `--file`, `bundle update --name` (a bundle
  cannot be renamed from the CLI; `bundle update` needs `--description`),
  `attach-bundle --priority`, stack
  `--description`, worker pool `--description` and `--type`.

## Global Flags

- `--config string`: Config file path (default: `$HOME/.zenfra/config.yaml`)
- `--output, -o string`: Output format: `table`, `json`, `yaml` (default: `table`)

With `-o json` or `-o yaml`, stdout holds only the result. Messages and
prompts go to stderr.

## Configuration

| Setting | Where |
|---|---|
| API endpoint | `ZENFRA_API_ENDPOINT`, else `api_url` in `~/.zenfra/config.yaml`, else `https://api.zenfra.cloud` |
| API key | `ZENFRA_API_TOKEN`, else `~/.zenfra/credentials` |

`~/.zenfra/credentials` holds the key and the endpoint it was checked with.
The file is not encrypted: it has mode 0600 (on Windows, the access rules of
your user profile folder). The stored key goes only to that endpoint, and
never over plain HTTP except to localhost. Run `zenfra login` again after you
change the endpoint.

## Development

### Prerequisites
- Go 1.26 (see `go.mod`)
- golangci-lint (for linting)

### Building
```bash
make build          # Build binary
make test           # Run tests
make test-coverage  # Run tests with coverage report
make lint           # Run linter
make verify         # Run all checks
make build-all      # Build for all platforms
```

### Contract tests
The unit tests use API responses copied by hand. The contract tests in
`contract/` run the built binary against a local Zenfra API that has fresh
test data. [contract/README.md](contract/README.md) gives the variables that
they need and the rules for a new test. `make contract` alone fails: the
variables are missing.

## Architecture

- `cmd/`: Cobra command definitions
- `internal/apiclient/`: HTTP client for the Zenfra API
- `internal/auth/`: API key storage and lookup
- `internal/config/`: Configuration management
- `internal/formatters/`: Output formatting (table, JSON, YAML)
- `internal/utils/`: Shared utilities and validation
- `pkg/types/`: API request and response types
- `contract/`: Contract tests against the real API (build tag `contract`)

## Security

- Do not give your API key to a different person: it acts as you.
- The credentials file has mode 0600 and is not encrypted.
- The delete commands and `run cancel` ask for confirmation; `--yes` skips
  the prompt. `run create` asks nothing: `--type DESTROY` submits a destroy
  run, which plans and then waits for approval.
- An API error never shows the key that the request sent: the CLI removes it.
  A usage error repeats the arguments as you typed them, so give your key
  with the prompt or `ZENFRA_API_TOKEN`, not as an argument.

## Contributing

1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Run `make verify` to ensure all checks pass
5. Submit a pull request

## License

MIT. See [LICENSE](LICENSE).

To report a security problem, see [SECURITY.md](SECURITY.md).

## Support

- Documentation: [Zenfra Docs](https://docs.zenfra.cloud)
- Issues: [GitHub Issues](https://github.com/ZenfraCloud/zenfra-cli/issues)
- CLI Help: `zenfra help` or `zenfra <command> --help`
