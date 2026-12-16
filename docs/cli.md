# airily.io CLI

Use `airilyio` to inspect an account, provision an available offering and follow its operation. Each command performs one [v1 API](https://github.com/airilyio/airilyio/blob/e10f59c327d4cb12cf5d322254cd8255abcff88d/openapi.yaml) call. Inspecting an operation and completing a Team binding are separate actions.

## Get started

Run the extracted binary directly or [install from source](https://github.com/airilyio/cli#install). Check `command -v airilyio` or `Get-Command airilyio -All` before changing your PATH. If you have a different program with this name, keep it in place and invoke the developer CLI by its full path.

To build a checkout with Go 1.24 or later, use a new directory in the repository root.

```sh
mkdir bin && go build -o ./bin/airilyio ./cmd/airilyio
./bin/airilyio --version
./bin/airilyio --help
```

On Windows, use `go build -o .\bin\airilyio.exe ./cmd/airilyio`. The examples below assume the binary is on your PATH. For automation, run the compiled binary directly to preserve exit codes.

Supply two environment variables to the process.

| Variable | Value |
| --- | --- |
| `AIRILYIO_API_ORIGIN` | Trusted HTTPS origin for your deployment, without a path. Local development also accepts HTTP on `127.0.0.1` or `[::1]`. |
| `AIRILYIO_ACCESS_TOKEN` | A current, short-lived human access token issued for that deployment's platform identity service. Supply the raw token through a secret manager. |

The CLI has no interactive login or automatic token refresh. A browser cookie, instance credential or service token cannot substitute for this user token. Ask the deployment operator about access if you have no token. Membership and grants are checked on every call. Keep tokens out of command lines, prompts and logs. Pin the origin in trusted configuration before giving automation a token.

## Read accounts and instances

```sh
airilyio accounts list --limit 10
airilyio instances list --account "$ACCOUNT"
airilyio instances get --account "$ACCOUNT" --instance "$INSTANCE"
airilyio operations get --account "$ACCOUNT" --operation "$OPERATION"
```

Select `ACCOUNT` explicitly from `data.accounts[].id`. Use the returned instance ID or the assigned Personal Shared identifier for an instance lookup. Use `data.operation.id` from a creation receipt for `OPERATION`.

Each list and the test ledger accept `--limit` (1–50, default 20) and `--after`. Pass the last `data.next_cursor` unchanged with the same account and filters. Stop when the cursor is absent.

## Provision an instance

The following command creates a **real local resource** on an isolated development deployment with Scoplen Team enabled. Review the account, deployment, offering, placement and authorization before using `--confirm`. Give each distinct request a unique key matching `^[a-z0-9][a-z0-9_-]{0,95}$` and persist it with the request before submission.

```sh
airilyio instances create --account "$ACCOUNT" --product scoplen --offering team \
  --region local --name "Development" --idempotency-key "$CREATE_KEY" --confirm
```

Use `--availability-zone` to request a specific supported zone. Omit it to use the deployment default. Local development can also support EvenRel through `--product auth --offering instance`. Hosted Scoplen Personal uses `--product scoplen --offering personal` with the region supplied by the deployment. One free Shared allocation is available per User across Spaces. Additional paid instances require a confirmed quote in the Console.

Save `data.instance.id` and `data.operation.id`. Poll `operations get` with backoff while the status is `queued` or `running`. On `failed`, inspect `error_code` before taking further action. On `succeeded`, check `instances get` for the current observed state and endpoint.

## Inspect usage

```sh
airilyio usage list --account "$ACCOUNT" --instance "$INSTANCE" \
  --from 2026-01-01T00:00:00Z --to 2026-02-01T00:00:00Z
airilyio usage list --account "$ACCOUNT" --source "$SOURCE" --event-id "$EVENT"
airilyio billing ledger --account "$ACCOUNT"
```

Usage accepts optional `--product`, `--instance` and `--meter` filters. Supply `--source` and `--event-id` together. UTC timestamps ending in `Z` allow up to six fractional digits. The start is inclusive and the end exclusive. Restart pagination to include late imports of earlier events.

Usage reports measured quantities. The ledger is available only on a loopback development deployment with test billing enabled. Preserve decimal strings for quantities and USD amounts. The CLI cannot make payments or submit purchases.

## Bind a Scoplen Team organization

A ready Team instance, current account membership and the instance grant `cloud.instances:bind_organization` are required for writes. The native organization owner approves the association separately.

```sh
airilyio bindings get --account "$ACCOUNT" --instance "$INSTANCE"
airilyio bindings start --account "$ACCOUNT" --instance "$INSTANCE" \
  --idempotency-key "$BIND_KEY" --link-file "$PRIVATE_NEW_FILE" --confirm
```

An unbound instance returns `{"data":null}`. The start receipt contains the attempt ID at `data.id` and an expiration time. Keep the receipt private. The CLI omits the approval link from stdout. The optional `--link-file` writes the link to a new file with mode 0600 on Unix. Use a private directory with restricted access on Windows. Existing files are never overwritten.

Give the link privately to the intended owner. Verify its destination against the trusted native deployment before opening it. The owner has five minutes to approve. Remove the file after use. The original airily.io user can then complete the same attempt.

```sh
airilyio bindings complete --account "$ACCOUNT" --instance "$INSTANCE" \
  --attempt "$ATTEMPT" --confirm
```

A result of `{"data":{"status":"pending"}}` means approval is outstanding. Retry completion with the same attempt after approval. Verify the resulting organization ID with `bindings get`.

## Automation and recovery

Successful API calls emit one JSON object with `data` on stdout. Failures emit an `error` object on stderr with `code`, HTTP `status` (zero if unavailable), `uncertain` and optionally `retry_after_seconds`. Help and version are plain text. The CLI refuses redirects and never automatically repeats a write.

| Exit | Meaning | Response |
| --- | --- | --- |
| 0 | Response received | Inspect the operation or binding state before declaring success. |
| 2 | Invalid arguments, missing confirmation or configuration | Correct local inputs. No request was made. |
| 3 | HTTP 4xx rejection | Check access, conflicts, capacity and any retry delay. |
| 4 | Read, protocol or local output error | Check the error code. For `BINDING_STARTED_LINK_NOT_SAVED`, the server already accepted the attempt. Recover with the same key and a new private path. |
| 5 | Write outcome or receipt uncertain | Reconcile with reads before considering a retry. |

If a write times out, output is lost or the process is interrupted, preserve the original actor, account, request and key. Check the operation, instances or association first. If necessary, recover a creation or binding start by replaying the identical request with the original key. For completion reuse the original attempt. A binding can reach the native service before the platform rechecks authorization, so even a 401, 404 or 409 may be uncertain. Never generate a new key to bypass a conflict. Stop and escalate if the original outcome cannot be established.
