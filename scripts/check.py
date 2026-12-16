"""Verify the v1 contract and public methods from the repository root."""

import subprocess
from pathlib import Path

import yaml
from openapi_spec_validator import validate


def run(*args):
    return subprocess.check_output(args, encoding="utf-8").strip()


spec = yaml.safe_load(Path("openapi/openapi.yaml").read_text(encoding="utf-8"))
validate(spec)
assert spec["info"]["version"] == "0.1.0"
assert run("go", "run", "./cmd/airilyio", "--version") == "0.1.0"
assert run("go", "list", "-m") == "github.com/airilyio/cli"
assert run("go", "list", "-m", "github.com/airilyio/go-airilyio") == "github.com/airilyio/go-airilyio v0.1.0"

go = run("go", "doc", "-short", "github.com/airilyio/go-airilyio.Client")
commands = {
    "listAccounts": "accounts list",
    "listInstances": "instances list",
    "getInstance": "instances get",
    "createInstance": "instances create",
    "getOperation": "operations get",
    "listUsageEvents": "usage list",
    "getBillingLedger": "billing ledger",
    "startTeamOrganizationBinding": "bindings start",
    "getTeamOrganizationBinding": "bindings get",
    "completeTeamOrganizationBinding": "bindings complete",
}
help_text = run("go", "run", "./cmd/airilyio", "--help")
found = set()
for path, item in spec["paths"].items():
    assert path.startswith("/api/v1/accounts"), path
    for verb, operation in item.items():
        if verb == "parameters":
            continue
        name = operation["operationId"]
        assert name in commands and name not in found, name
        found.add(name)
        assert operation["security"] == [{"PlatformPrincipal": []}], name
        assert f") {name[0].upper() + name[1:]}(" in go, name
        assert commands[name] in help_text, name
        keys = [p for p in operation.get("parameters", []) if p.get("name") == "Idempotency-Key"]
        if name in {"createInstance", "startTeamOrganizationBinding"}:
            assert len(keys) == 1 and keys[0]["in"] == "header" and keys[0]["required"], name
        else:
            assert not keys, name
assert found == commands.keys()
print(f"API {spec['info']['version']} · {len(found)} commands · OpenAPI, Go SDK and CLI checked")
