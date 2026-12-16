"""Verify the package contents, Go build metadata and native CLI offline."""

import hashlib
import platform
import subprocess
import tarfile
import tempfile
import zipfile
from pathlib import Path


def run(*args):
    return subprocess.check_output(args, encoding="utf-8").strip()


version = run("go", "run", "./cmd/airilyio", "--version")
out = Path("dist", "v" + version)
host = platform.system().lower(), {"aarch64": "arm64", "x86_64": "amd64"}.get(
    platform.machine().lower(), platform.machine().lower()
)
checksums = []
for system in ("darwin", "linux", "windows"):
    for arch in ("amd64", "arm64"):
        binary, suffix = ("airilyio.exe", "zip") if system == "windows" else ("airilyio", "tar.gz")
        path = out / f"airilyio-v{version}-{system}-{arch}.{suffix}"
        checksums.append(f"{hashlib.sha256(path.read_bytes()).hexdigest()}  {path.name}\n")
        names = [binary, "LICENSE", "cli.md"]
        if system == "windows":
            with zipfile.ZipFile(path) as archive:
                assert archive.namelist() == names
                contents = [archive.read(name) for name in names]
        else:
            with tarfile.open(path, "r:gz") as archive:
                assert archive.getnames() == names
                assert all(member.isfile() for member in archive.getmembers())
                assert archive.getmember(binary).mode == 0o755
                contents = [archive.extractfile(name).read() for name in names]
        assert contents[1] == Path("LICENSE").read_bytes()
        assert contents[2] == Path("docs/cli.md").read_bytes()
        with tempfile.TemporaryDirectory() as work:
            exe = Path(work, binary)
            exe.write_bytes(contents[0])
            exe.chmod(0o700)
            info = run("go", "version", "-m", exe)
            assert "go1.26.12" in info and "path\tgithub.com/airilyio/cli/cmd/airilyio" in info
            assert "dep\tgithub.com/airilyio/go-airilyio\tv0.1.0\t" in info
            assert f"GOOS={system}" in info and f"GOARCH={arch}" in info and "CGO_ENABLED=0" in info
            if (system, arch) == host:
                assert run(exe, "--version") == version
                assert "accounts list" in run(exe, "--help")
                print(f"Executed {system}/{arch} CLI")
assert (out / "SHA256SUMS").read_bytes() == "".join(checksums).encode("ascii")
print(f"Verified {len(checksums)} archives for airilyio v{version}")
