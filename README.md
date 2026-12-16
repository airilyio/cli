# airily.io CLI

Inspect instances, track provisioning and read metered usage from a terminal
or an automation runner. The [command guide](docs/cli.md) covers all ten
[v1 API operations](openapi/openapi.yaml), JSON output and error recovery.

**Developer preview · v0.1.0**

airily.io is in Private Alpha. Live requests require an API-enabled deployment
and a short-lived human access token issued for that deployment. A Console
invitation alone does not grant API access. This preview has no public hosted
API endpoint, interactive login or independent agent credentials.

## Install

Check for an existing command with `command -v airilyio` on macOS or Linux
or `Get-Command airilyio -All` in PowerShell. If you already use another
program named `airilyio`, keep this CLI in a separate directory and invoke
it by its full path. Avoid replacing an existing binary or changing which
program your scripts run.

### Homebrew

On macOS or Linux with Homebrew 6 or later, add the
[airily.io tap](https://github.com/airilyio/homebrew-tap) once and trust
only the `airilyio` formula.

```sh
brew tap airilyio/tap
brew trust --formula airilyio/tap/airilyio
```

Then use the short name.

```sh
brew install airilyio
airilyio --version
brew test airilyio
```

You can also install directly with `brew install airilyio/tap/airilyio`.
Use `brew upgrade airilyio` to update and `brew uninstall airilyio` to remove it.

### Windows

Use the x64 or ARM64 archive below. The [WinGet submission](https://github.com/microsoft/winget-pkgs/pull/508026)
uses the identifier `airilyio.CLI`. Check the community catalog with
`winget show --exact --id airilyio.CLI --source winget` before relying on
WinGet for installation.

### GitHub Releases

Download a [v0.1.0 archive and SHA256SUMS](https://github.com/airilyio/cli/releases/tag/v0.1.0).
Choose `amd64` for x86-64 or `arm64` for Apple silicon and other ARM64 systems.

| Platform | x86-64 | ARM64 |
| --- | --- | --- |
| macOS | [darwin-amd64.tar.gz](https://github.com/airilyio/cli/releases/download/v0.1.0/airilyio-v0.1.0-darwin-amd64.tar.gz) | [darwin-arm64.tar.gz](https://github.com/airilyio/cli/releases/download/v0.1.0/airilyio-v0.1.0-darwin-arm64.tar.gz) |
| Linux | [linux-amd64.tar.gz](https://github.com/airilyio/cli/releases/download/v0.1.0/airilyio-v0.1.0-linux-amd64.tar.gz) | [linux-arm64.tar.gz](https://github.com/airilyio/cli/releases/download/v0.1.0/airilyio-v0.1.0-linux-arm64.tar.gz) |
| Windows | [windows-amd64.zip](https://github.com/airilyio/cli/releases/download/v0.1.0/airilyio-v0.1.0-windows-amd64.zip) | [windows-arm64.zip](https://github.com/airilyio/cli/releases/download/v0.1.0/airilyio-v0.1.0-windows-arm64.zip) |

Compare the archive's SHA-256 digest with its entry in `SHA256SUMS` using
`shasum -a 256`, `sha256sum` or PowerShell's `Get-FileHash`. These preview
binaries are unsigned. Extract into a new, private directory. Run
`./airilyio --help` or `.\airilyio.exe --help` there. Help and version checks
work offline.

### Go

Use Go 1.24 or later with `GOBIN` set to a new, empty directory. For example,
in a POSIX shell, install into a dedicated location under your home directory.

```sh
bin="$HOME/.local/airilyio-cli-v0.1.0"
mkdir -p "$HOME/.local" &&
  mkdir "$bin" &&
  GOBIN="$bin" go install github.com/airilyio/cli/cmd/airilyio@v0.1.0 &&
  "$bin/airilyio" --version
```

## Read an account

Set `AIRILYIO_API_ORIGIN` to the deployment's trusted HTTPS origin without a
path. Provide the raw `AIRILYIO_ACCESS_TOKEN` through the runner's secret
manager. Keep it out of command lines, prompts and logs.

The examples assume the developer CLI is the selected `airilyio` command.

```sh
airilyio accounts list --limit 10
airilyio instances list --account "$ACCOUNT_ID"
airilyio usage list --account "$ACCOUNT_ID" --limit 10
```

Select `ACCOUNT_ID` from `data.accounts[].id`. API calls emit JSON on stdout
and structured errors on stderr. All writes require `--confirm`. Inspect the
operation or binding state before declaring success. On exit 5 or a lost
receipt, reconcile the original request first. See the
[recovery guide](docs/cli.md#automation-and-recovery).

## Verify a checkout

Run `go mod verify`, `go test -race ./...` and `go vet ./...`. The tests use
loopback HTTP servers. Use `bash openapi/verify.sh` to compare the bundled
API with its pinned source. Use
`uv run --with openapi-spec-validator==0.9.0 python scripts/check.py` to
check the CLI and the [Go SDK](https://github.com/airilyio/go-airilyio)
against the contract.

For reproducible release archives, use Go 1.26.12 from a clean checkout.
Run `go run ./scripts/release.go` and `python scripts/verify.py` (Python 3.11+).
The build creates six archives and `SHA256SUMS` under `dist/v0.1.0/` and
refuses to overwrite an existing release directory.

[API and agent skill](https://github.com/airilyio/airilyio) · [Apache 2.0](LICENSE)
