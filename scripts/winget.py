"""Generate one WinGet submission from a public, versioned GitHub release."""

import argparse
import hashlib
import io
import json
import re
import struct
import subprocess
import urllib.request
import zipfile
from pathlib import Path

SCHEMA = "1.28.0"
PRODUCTS = {
    "airilyio/cli": {
        "id": "airilyio.CLI",
        "name": "airily.io CLI",
        "publisher": "airily.io",
        "homepage": "https://airily.io/",
        "description": "Inspect instances, provisioning and usage on an API-enabled airily.io deployment.",
        "command": "airilyio",
        "architectures": ("amd64", "arm64"),
    },
}
ARCHITECTURES = {"amd64": ("x64", 0x8664), "arm64": ("arm64", 0xAA64)}


def check_zip(data, executable, architecture):
    with zipfile.ZipFile(io.BytesIO(data)) as archive:
        names = set()
        for item in archive.infolist():
            name = item.filename.casefold().replace("\\", "/")
            if name in names or "/" in name or ":" in name or name in {".", ".."}:
                raise ValueError(f"Unexpected archive path {item.filename!r}")
            names.add(name)
            if (item.external_attr >> 16) & 0o170000 == 0o120000:
                raise ValueError("Links are not allowed in the release archive")
        if archive.getinfo(executable).file_size > 256 * 1024 * 1024:
            raise ValueError("Executable exceeds 256 MiB")
        binary = archive.read(executable)
    offset = struct.unpack_from("<I", binary, 0x3C)[0]
    if binary[:2] != b"MZ" or binary[offset:offset + 4] != b"PE\0\0":
        raise ValueError(f"Invalid PE file {executable}")
    if struct.unpack_from("<H", binary, offset + 4)[0] != ARCHITECTURES[architecture][1]:
        raise ValueError(f"Wrong architecture for {executable}")
    return hashlib.sha256(binary).hexdigest()


def release_assets(repository, tag, product):
    # gh handles authentication only for the GitHub API. Asset downloads are public.
    release = json.loads(subprocess.check_output(["gh", "api", f"repos/{repository}/releases/tags/{tag}"]))
    if release["tag_name"] != tag or release["draft"]:
        raise ValueError("Expected a published release at the requested tag")
    assets = {a["name"]: a for a in release["assets"]}
    base = f"https://github.com/{repository}/releases/download/{tag}/"

    def download(name, limit):
        asset = assets[name]
        url = base + name
        if asset["browser_download_url"] != url or not 0 < asset["size"] <= limit:
            raise ValueError(f"Unexpected URL or size for {name}")
        with urllib.request.urlopen(url, timeout=90) as response:
            data = response.read(asset["size"] + 1)
        digest = hashlib.sha256(data).hexdigest()
        if len(data) != asset["size"] or asset["digest"] != f"sha256:{digest}":
            raise ValueError(f"Release asset digest mismatch for {name}")
        return data, digest

    sums = None
    if "SHA256SUMS" in assets:
        sums = download("SHA256SUMS", 1024 * 1024)[0].decode("utf-8").splitlines()
    command = product["command"]
    result = []
    for arch in product["architectures"]:
        name = f"{command}-{tag}-windows-{arch}.zip"
        data, digest = download(name, 256 * 1024 * 1024)
        if sums is not None:
            hashes = [m[1].lower() for line in sums
                      if (m := re.fullmatch(r"([0-9a-fA-F]{64})\s+\*?" + re.escape(name), line))]
            if hashes != [digest]:
                raise ValueError(f"Checksum mismatch for {name}")
        executable_hash = check_zip(data, command + ".exe", arch)
        print(f"{name}  {digest}")
        result.append((arch, base + name, digest, executable_hash))
    return result


def write_manifests(output, repository, tag, product, assets):
    identifier = product["id"]
    version = tag[1:]
    command = product["command"]
    root = f"https://github.com/{repository}"
    directory = output / "manifests" / identifier[0].lower() / Path(*identifier.split(".")) / version
    directory.mkdir(parents=True, exist_ok=False)

    def write(kind, suffix, fields):
        header = f"# yaml-language-server: $schema=https://aka.ms/winget-manifest.{kind}.{SCHEMA}.schema.json"
        body = f"{header}\n\nPackageIdentifier: {identifier}\nPackageVersion: {version}\n{fields}"
        body += f"ManifestType: {kind}\nManifestVersion: {SCHEMA}\n"
        (directory / f"{identifier}{suffix}.yaml").write_text(body, encoding="utf-8", newline="\n")

    write("version", "", "DefaultLocale: en-US\n")
    write("defaultLocale", ".locale.en-US", f"""PackageLocale: en-US
Publisher: {product['publisher']}
PublisherUrl: {product['homepage']}
PackageName: {product['name']}
PackageUrl: {root}
License: Apache-2.0
LicenseUrl: {root}/blob/{tag}/LICENSE
ShortDescription: {product['description']}
Moniker: {command}
ReleaseNotesUrl: {root}/releases/tag/{tag}
""")
    installer = f"""InstallerType: zip
NestedInstallerType: portable
NestedInstallerFiles:
- RelativeFilePath: {command}.exe
  PortableCommandAlias: {command}
Commands:
- {command}
Installers:
"""
    for arch, url, digest, _ in assets:
        installer += f"- Architecture: {ARCHITECTURES[arch][0]}\n  InstallerUrl: {url}\n  InstallerSha256: {digest.upper()}\n"
    write("installer", ".installer", installer)
    return directory


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repository", choices=PRODUCTS, required=True)
    parser.add_argument("--tag", required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--github-output", type=Path)
    args = parser.parse_args()
    if not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", args.tag):
        parser.error("Use a version tag such as v0.1.0")
    product = PRODUCTS[args.repository]
    assets = release_assets(args.repository, args.tag, product)
    directory = write_manifests(args.output, args.repository, args.tag, product, assets)
    print(directory)
    if args.github_output:
        with args.github_output.open("a", encoding="utf-8") as output:
            print(f"directory={directory.resolve()}", file=output)
            print(f"command={product['command']}", file=output)
            print(f"name={product['name']}", file=output)
            print(f"sha256={next(d for arch, _, _, d in assets if arch == 'amd64')}", file=output)


if __name__ == "__main__":
    main()
