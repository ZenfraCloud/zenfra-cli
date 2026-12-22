# Contract tests

These tests run the built `zenfra` binary against a local Zenfra API that
has fresh test data. They prove the request and response shapes that the
unit tests only copy by hand. They have the build tag `contract`, so
neither `go test ./...` nor the CI of this repository runs them.

## How to run

A harness starts a local Zenfra API, makes a new organization with test data
(the seed), then runs `make contract` in this checkout with the variables
below. Each seed is for one run: the waiting runs are single use, so a new
run needs a new seed. `make contract` alone fails: the variables are missing.

The harness fails the suite on any `skip`, `fail` or `build-fail`
event. It also needs a package `pass`, a `pass` of `TestContractCoverage` and
the `pass` of one more test. So:

- no test calls `t.Skip`;
- `make contract` runs `go test -tags contract -count=1 -json` over
  `./contract` only (one package with tests), with no `-run` or `-skip`, and
  keeps the exit status of `go test`;
- no test or message prints a key: every message goes through `errorf` or
  `fatalf`, which redact the whole message (the seeded keys and any
  `zenfra_...` or `wp_<id>.<secret>` key).

## Variables

The harness sets these names. They are a contract with the harness: do not
rename or remove one, and add a new one to the harness first. A missing or empty value fails the suite before any CLI call.

| Variable | Value |
|---|---|
| `ZENFRA_CONTRACT_ENDPOINT` | base URL of the local API, `http` on a loopback host (any other value fails the suite) |
| `ZENFRA_CONTRACT_ADMIN_TOKEN` | API key of person A, an Admin (key role `admin`) |
| `ZENFRA_CONTRACT_ADMIN_EMAIL` | email of person A |
| `ZENFRA_CONTRACT_APPROVER_TOKEN` | API key of person B, an Admin (key role `write`) |
| `ZENFRA_CONTRACT_ORG_ID` | organization of A and B |
| `ZENFRA_CONTRACT_SPACE_ID` | child space under the root space, with bundle inheritance on |
| `ZENFRA_CONTRACT_WORKER_POOL_ID` | private pool with one live worker |
| `ZENFRA_CONTRACT_STACK_ID` | stack in `SPACE_ID` on `WORKER_POOL_ID`, with `FINISHED_RUN_ID` and the auto-attached `AUTO_BUNDLE_ID` |
| `ZENFRA_CONTRACT_AUTO_BUNDLE_ID` | bundle attached to `STACK_ID` by label |
| `ZENFRA_CONTRACT_FINISHED_RUN_ID` | PROPOSED run on `STACK_ID`, FINISHED, with logs |
| `ZENFRA_CONTRACT_QUORUM_RUN_ID` | TRACKED run that waits for two approvals; used up by `TestRunApproveQuorum` |
| `ZENFRA_CONTRACT_PARKED_RUN_ID` | TRACKED run that waits for two approvals; used up by `TestRunCancelWaiting` |
| `ZENFRA_CONTRACT_VCS_PROVIDER` | provider of `VCS_REPOSITORY_ID`, such as `gitlab` |
| `ZENFRA_CONTRACT_VCS_INTEGRATION_ID` | active VCS integration of the organization, usable from `SPACE_ID` |
| `ZENFRA_CONTRACT_VCS_REPOSITORY_ID` | enabled repository of `VCS_INTEGRATION_ID` that a stack in `SPACE_ID` can use |
| `ZENFRA_CONTRACT_CLOUD_INTEGRATION_ID` | active AWS integration in `SPACE_ID`, fake role, never verified |

`make contract` also sets `ZENFRA_CLI_BIN`, the path of the binary it built.

Seed facts the tests use besides the table: `bundle create` puts a bundle in
the root space, and it attaches to a stack in `SPACE_ID` only because that
space inherits bundles.

## Rules for a new test

- Each top-level test is one scenario. `newCLI(t)` gives it its own `HOME`.
  Each call gets only that `HOME`, `ZENFRA_API_ENDPOINT` and a seeded key
  (`as("")` uses the stored credentials). Nothing comes from your shell or
  your `~/.zenfra`.
- Run the binary through `ok`, `fails` or `jsonObj`, with the command path as
  the first literal arguments (`c.ok("space", "get", id)`).
  `TestContractCoverage` reads these calls in the Go tests of the files that
  this build compiles, finds the command each call selects with cobra, and
  fails when a command that calls the API has no call.
- Write test messages with `errorf` and `fatalf`, never `t.Errorf` or
  `t.Fatalf`.
- Check reads in table mode. `-o json` of a read only repeats the API object,
  but the table shows what the CLI decoded.
- Lists: check that the expected IDs are present, never a count. The tests
  share one organization.
- No `t.Parallel`.
