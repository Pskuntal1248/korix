"""Offline, explicit build-context preparation. Does not build or run an image."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import shutil
import tempfile
from .control import load_bounded
from .native import catalog_names

LICENSE_SHA256 = "625f0f619133f89bbbb2abe37369613dfa1885eba1e50d02170deb62bb42cb6b"
BINARY_SHA256 = "7df4e4136301f16589b0f30bf91a61380fca5f8ef22dd36570f5ebe1d4ec802c"


def prepare(binary, license_file, catalog_file, base, cap, destination, build_download=False):
    if not re.fullmatch(r"(?:[a-z0-9][a-z0-9./:_-]*)@sha256:[a-f0-9]{64}", base):
        raise ValueError("explicit immutable Python3 glibc linux/amd64 base required")
    if type(cap) is not int or not 1 <= cap <= 65536:
        raise ValueError("exact controller reply cap required")
    binary, license_file = Path(binary) if binary else None, Path(license_file)
    destination = Path(destination).absolute()
    if destination.exists() or destination.is_symlink():
        raise ValueError("new dedicated build-context destination required")
    if not build_download and (binary is None or binary.is_symlink() or not binary.is_file() or not 1 <= binary.stat().st_size <= 300_000_000):
        raise ValueError("reviewed binary file required")
    if license_file.is_symlink() or not license_file.is_file() or license_file.stat().st_size > 65536:
        raise ValueError("bounded vendor license required")
    license_text = license_file.read_text(encoding="utf-8")
    if hashlib.sha256(license_file.read_bytes()).hexdigest() != LICENSE_SHA256:
        raise ValueError("vendor MIT license notice required")
    catalog = load_bounded(catalog_file)
    catalog_names(catalog)
    # All validation and copies precede the atomic rename. No partial context
    # is presented as ready after a failure; no model/build/network commands.
    with tempfile.TemporaryDirectory(prefix=".korix-image-", dir=destination.parent) as temp:
        root = Path(temp) / "context"
        root.mkdir()
        if not build_download:
            shutil.copyfile(binary, root / "opencode")
            if hashlib.sha256((root / "opencode").read_bytes()).hexdigest() != BINARY_SHA256:
                raise ValueError("binary differs from reviewed OpenCode1.19.5 linux-x64-baseline")
            (root / "opencode").chmod(0o555)
        (root / "OPENCODE-LICENSE").write_text(license_text, encoding="utf-8")
        (root / "tools.json").write_text(json.dumps(catalog, separators=(",", ":")), encoding="utf-8")
        modules = Path(__file__).resolve().parent
        target = root / "korix_adapter"
        target.mkdir()
        for source in sorted(modules.glob("*.py")):
            if source.is_symlink():
                raise ValueError("adapter source symlink refused")
            shutil.copyfile(source, target / source.name)
        entry = ["python3", "-m", "korix_adapter.supervisor", "--timeout", "300", "--opencode-catalog", "/opt/korix/tools.json", "--opencode-max-tokens", str(cap), "--", "python3", "-m", "korix_adapter.opencode_client", "--binary", "/opt/korix/opencode", "--catalog", "/opt/korix/tools.json", "--timeout", "290"]
        (root / "launch.py").write_text("import os,sys\nfrom korix_adapter.client_profile import launch_args\na=launch_args("+repr(entry)+",os.environ,'opencode')\nos.execv(sys.executable,a)\n",encoding="utf-8")
        dockerfile = "\n".join([
            "# Prepared offline. Build/run/containment acceptance still required.",
            "FROM --platform=linux/amd64 " + base,
            "ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 TMPDIR=/work PYTHONPATH=/opt/korix",
            "WORKDIR /opt/korix",
            "COPY --chmod=0555 korix_adapter /opt/korix/korix_adapter",
            "COPY --chmod=0444 tools.json OPENCODE-LICENSE launch.py /opt/korix/",
            *([] if build_download else ["COPY --chmod=0555 opencode /opt/korix/opencode"]),
            *(["RUN python3 -m korix_adapter.opencode_vendor --install /opt/korix/opencode"] if build_download else []),
            "USER 65534:65534",
            "CMD " + json.dumps(["python3", "/opt/korix/launch.py"]), ""])
        (root / "Dockerfile").write_text(dockerfile, encoding="utf-8")
        files = {str(p.relative_to(root)): hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(root.rglob("*")) if p.is_file()}
        (root / "manifest.json").write_text(json.dumps({"client": "OpenCode1.19.5 linux-x64-baseline", "base": base, "reply_cap": cap, "files": files, "verified_container": False, "fixed_vendor_download_at_build": build_download}, indent=2) + "\n", encoding="utf-8")
        root.rename(destination)
    return destination


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    group = parser.add_mutually_exclusive_group(required=True)
    group.add_argument("--binary")
    group.add_argument("--build-download", action="store_true", help="Prepare small context; explicit later build downloads fixed hash-verified vendor archive")
    parser.add_argument("--license", required=True)
    parser.add_argument("--catalog", required=True)
    parser.add_argument("--base", required=True)
    parser.add_argument("--max-tokens", required=True, type=int)
    parser.add_argument("--destination", required=True)
    args = parser.parse_args()
    prepare(args.binary, args.license, args.catalog, args.base, args.max_tokens, args.destination, args.build_download)
    print("Offline build context prepared. Image build/run/isolation acceptance NOT verified.")


if __name__ == "__main__":
    main()
