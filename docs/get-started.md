# Get started

Everything you need to go from a fresh clone to a first commit that passes CI. The root [README](../README.md) has the three-command version; this document explains what those commands do and what to do when they fail.

## Prerequisites

Install these yourself. `make setup` only checks that they exist, it never installs them.

| Tool | Notes |
|---|---|
| Git | |
| .NET SDK | Version pinned in [`global.json`](../global.json). If it is missing, `dotnet` commands fail with a message naming the required version. |
| Go | Version comes from each module's `go.mod`. Go downloads the matching toolchain automatically, so any recent Go is enough to bootstrap. |
| Docker with Compose | Runs Postgres, Kafka, the auth mock and the Envoy gateway (and later the other infrastructure); see `make up`. |
| make | Linux/macOS: preinstalled or via the package manager. Windows: `scoop install make` or `choco install make`, and run it from Git Bash because the Makefile uses `bash` and `find`. |

## Setup

```bash
git clone <repo-url>
cd Taakht
make setup
```

`make setup` runs four targets in order. Each is safe to re-run and skips work that is already done.

| Target | What it does |
|---|---|
| `make prereqs` | Checks that `git`, `dotnet`, `go` and `docker` are on `PATH` and that the SDK required by `global.json` is installed. Reports only. |
| `make tools` | Installs `lefthook`, `golangci-lint` and `buf` with `go install` if they are not already on `PATH`. |
| `make hooks` | Runs `lefthook install`, which registers the git hooks defined in [`lefthook.yml`](../lefthook.yml). |
| `make dev-keys` | Creates the RS256 dev key pair and the JWKS file in `.dev-keys/` if they do not exist yet. |

`go install` places binaries in `$(go env GOPATH)/bin`. That directory must be on your `PATH`; if it is not, `make tools` stops with a message telling you so.

`make dev-keys` writes the private key `.dev-keys/jwt-private.pem` for the auth mock and the public key as `.dev-keys/jwks.json` for Envoy. The folder is git-ignored, so every machine and the shared server generate their own pair and the keys are never committed. These are throwaway development keys, not real secrets; the private key is readable by the non-root auth mock container.

## The edge

The gateway is the only public entry point. On a laptop it listens on `http://localhost:8080`; `POST /v1/auth/login` is public, and every other route needs `Authorization: Bearer <token>`. If 8080 is reserved on Windows (Hyper-V excluded ranges), set `GATEWAY_PORT=18080` in `deploy/compose/.env` and use that port in the URLs. See [gateway/README.md](../gateway/README.md) for the route table, the JWT contract and the smoke-test commands.

## Everyday commands

| Command | What it does |
|---|---|
| `make fmt` | Auto-fixes formatting and style for .NET and Go. |
| `make lint` | Checks everything without fixing anything. This is exactly what CI runs. |
| `make test` | Runs all .NET and Go tests (Go with `-race`). |
| `make generate` | Generates the Go code from the Protobuf contracts in `api/` into `gen/go`; it is not committed. `lint` and `test` run it first, and it needs network access to buf.build. |
| `make gen-users` | Regenerates the auth mock's user file (`src/mocks/auth/data/users.json`) from `tools/seed-users`; the file is committed. |
| `make gen-users-check` | Verifies the committed user file matches the generator. `make lint` runs it. |
| `make seed` | Logs in through the auth mock and seeds demo Ads (12 named-user + 1000 bulk Ads) through the Envoy gateway (`tools/seed-ads`); idempotent. |
| `make gateway` | Rebuilds the Envoy gateway image after a proto or gateway config change. |
| `make dev-keys` | Creates the RS256 dev key pair and JWKS in `.dev-keys/` when missing; safe to re-run. |
| `make up` | Creates the dev keys first, then starts Postgres, Kafka, the auth and taxonomy mocks, the Ad service, and the Envoy gateway with Docker Compose and creates the Kafka topics. The edge is at `http://localhost:8080`. `make down` stops them and keeps the data; `make reset` stops them and deletes the data. |
| `make up-server` | The same for the shared server: only the base compose file; only the gateway publishes a port. |

Run `make` with no arguments to list all targets.

Each .NET service has its own solution file and each Go service its own module. The targets above discover them automatically (every `*.sln`/`*.slnx` and every `go.mod` in the repo) and run the command once per solution or module, so adding a service needs no Makefile change.

## What happens when you commit

[`lefthook.yml`](../lefthook.yml) defines the git hooks. Only the definition is committed; the installed hooks live in `.git/hooks/` and are created by `make hooks`.

**pre-commit** works on staged files only and fixes what can be fixed mechanically, re-staging the result:

1. `dotnet format whitespace` on staged C# and project files (folder mode, no solution needed)
2. `golangci-lint fmt` in every Go module
3. `golangci-lint run --fix --new-from-rev=HEAD` in every Go module, so only issues you introduced block the commit

Style fixes for C# (usings, braces, `var`, and so on) need a loaded project, so the hook does not apply them. Use format-on-save in your IDE or run `make fmt`; CI verifies them.

**commit-msg** requires a [Conventional Commits](https://www.conventionalcommits.org) message such as `feat(reputation): add score projection`.

Anything the tools cannot fix on their own, such as nullable warnings, unchecked errors, missing `CancellationToken` or `context.Context` propagation, and naming violations, fails the commit and must be fixed by hand.

To skip the hooks for one commit, use `git commit --no-verify`. CI runs the same checks without fixing anything, so a skipped hook only moves the failure to the pull request. To change hook behavior on your machine only, create `lefthook-local.yml` (git-ignored).

## Continuous integration

[`.github/workflows/ci.yml`](../.github/workflows/ci.yml) runs on every pull request and on pushes to `main`.

- A change-detection job decides whether .NET or Go files changed, so unrelated stacks are skipped.
- The .NET job runs once per solution, discovered from the `*.sln`/`*.slnx` files: restore, format check, Release build (analyzers run as errors) and tests.
- The Go job runs once per module, discovered from the `go.mod` files: `golangci-lint` and `go test -race`.
- If any .NET or Go file or shared config changes, all solutions or modules of that stack run. Narrowing this to affected services only is a possible later optimization.
- Every commit message in a pull request must follow Conventional Commits and the branch must contain no merge commits, because PRs are merged with "Rebase and merge" and each commit lands on `main` as written (the `commit-messages` job checks this).
- `ci-ok` is the single required status check for branch protection.

## Code quality configuration

| Concern | Where it is configured |
|---|---|
| Editor formatting (charset, indentation, line endings) | [`.editorconfig`](../.editorconfig) |
| .NET analyzers, nullable, warnings as errors | [`Directory.Build.props`](../Directory.Build.props) and `.editorconfig` |
| Central NuGet package versions | [`Directory.Packages.props`](../Directory.Packages.props) |
| Go linters and formatters | [`.golangci.yml`](../.golangci.yml) |
| Line endings in git | [`.gitattributes`](../.gitattributes) |
| Ignored files | [`.gitignore`](../.gitignore) |

Package versions are declared only in `Directory.Packages.props`; project files reference packages without a `Version` attribute.

## Conventions

- All repository content is English: code, comments, docs, configs, commit messages.
- Persian appears only as localized user-facing messages, kept in resource files (UTF-8).
- Never commit secrets. Keep local configuration in `.env` or `appsettings.Local.json`, both git-ignored.

## Troubleshooting

| Symptom | Cause and fix |
|---|---|
| Commits go through without any checks | Hooks are not installed. Run `make hooks`. |
| `make tools` says a tool is not on `PATH` | Add `$(go env GOPATH)/bin` to `PATH` and open a new shell. |
| `dotnet` complains about a missing SDK | Install the version pinned in `global.json`. |
| `make: command not found` on Windows | Install make (see Prerequisites) and use Git Bash. |
| `make lint` passes locally but CI fails | Make sure you ran it from the repo root with the same SDK version, and that you did not commit with `--no-verify` after a failed hook. |
| `ports are not available` for 8080 or 9094 | Windows/Hyper-V has reserved the port. For the edge, set `GATEWAY_PORT` in `deploy/compose/.env` to a free port such as 18080. Kafka's 9094 is only needed for the full stack; for the edge smoke test, start only `auth` and `gateway`. |
