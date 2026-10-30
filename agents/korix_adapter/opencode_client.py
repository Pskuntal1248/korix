"""Pinned OpenCode launcher for the explicit local bridge.

Requires reviewed immutable binary/catalog and controller-owned task/reply cap.
No live install, saved account, remote model URL, credential or hidden grader.
Container isolation and outer deadline/cleanup are supplied by the controller.
"""

import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
from .control import load_bounded
from .native import catalog_names
from .opencode_vendor import BINARY_SHA256, BINARY_BYTES


def configuration(catalog, socket_path, base_url, cap, module_root, catalog_file):
    if type(cap) is not int or not 1 <= cap <= 65536:
        raise ValueError("exact controller reply cap required")
    names = catalog_names(catalog)
    if not base_url.startswith("http://127.0.0.1:") or not base_url.endswith("/v1"):
        raise ValueError("container-local controller bridge required")
    from urllib.parse import urlsplit

    url = urlsplit(base_url)
    if (
        url.hostname != "127.0.0.1"
        or url.username
        or url.password
        or url.query
        or url.fragment
        or url.path != "/v1"
        or not url.port
    ):
        raise ValueError("fixed local bridge required")
    aliases = {"korix_" + tool["name"]: True for tool in catalog}
    return {
        "model": "local/korix-controller",
        "autoupdate": False,
        "share": "disabled",
        "enabled_providers": ["local"],
        "provider": {
            "local": {
                "npm": "@ai-sdk/openai-compatible",
                "name": "Korix private controller",
                "options": {"baseURL": base_url},
                "models": {
                    "korix-controller": {
                        "name": "korix-controller",
                        "tool_call": True,
                        "limit": {"context": 32768, "output": cap},
                    }
                },
            }
        },
        "tools": dict({"*": False}, **aliases),
        "permission": dict({"*": "deny"}, **{key: "allow" for key in aliases}),
        "mcp": {
            "korix": {
                "type": "local",
                "enabled": True,
                "command": [
                    sys.executable,
                    "-m",
                    "korix_adapter",
                    "--socket",
                    socket_path,
                    "--catalog",
                    str(Path(catalog_file).resolve()),
                ],
                "environment": {"PYTHONPATH": str(module_root)},
            }
        },
    }


def run(binary, catalog_file, timeout=300):
    if (
        not os.path.isabs(binary)
        or not os.path.isfile(binary)
        or not 0 < timeout <= 3600
    ):
        raise ValueError("fixed reviewed client binary and deadline required")
    binary_path = Path(binary)
    if binary_path.is_symlink() or binary_path.stat().st_size != BINARY_BYTES:
        raise ValueError("exact reviewed client file required")
    digest = hashlib.sha256()
    with binary_path.open("rb") as stream:
        for data in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(data)
    if digest.hexdigest() != BINARY_SHA256:
        raise ValueError("client binary differs from reviewed hash")
    task = os.environ.get("KORIX_TASK", "")
    if not task or len(task.encode()) > 8192:
        raise ValueError("bounded complete controller task required")
    cap = int(os.environ["KORIX_MODEL_MAX_TOKENS"])
    if not 1 <= cap <= 65536:
        raise ValueError("controller reply cap required")
    catalog = load_bounded(catalog_file)
    with tempfile.TemporaryDirectory(prefix="korix-opencode-") as home:
        if (
            subprocess.run(
                [binary, "--version"],
                env={"PATH": "/usr/bin:/bin", "HOME": home, "TMPDIR": home},
                capture_output=True,
                text=True,
                timeout=5,
                check=True,
            ).stdout.strip()
            != "1.19.5"
        ):
            raise ValueError("exact OpenCode1.19.5 required")
        config = configuration(
            catalog,
            os.environ["KORIX_CONTROLLER_SOCKET"],
            os.environ["KORIX_CHAT_BASE_URL"],
            cap,
            Path(__file__).resolve().parents[1],
            catalog_file,
        )
        path = Path(home) / "opencode.json"
        path.write_text(json.dumps(config), encoding="utf-8")
        env = {
            "HOME": home,
            "TMPDIR": home,
            "XDG_CONFIG_HOME": home + "/config",
            "XDG_DATA_HOME": home + "/data",
            "XDG_CACHE_HOME": home + "/cache",
            "PATH": "/usr/bin:/bin",
            "OPENCODE_CONFIG": str(path),
            "OPENCODE_DISABLE_AUTOUPDATE": "true",
            "OPENCODE_DISABLE_MODELS_FETCH": "true",
            "OPENCODE_DISABLE_SHARE": "true",
            "OPENCODE_DISABLE_PROJECT_CONFIG": "true",
            "OPENCODE_DISABLE_AUTOCOMPACT": "true",
            "OPENCODE_DISABLE_FFF": "true",
            # Pinned client starts an internal background npm plugin install.
            # NpmConfig reads these exact npm settings. Fail offline rather
            # than fetching runtime code or running vendor scripts.
            "npm_config_offline": "true",
            "npm_config_ignore_scripts": "true",
            "npm_config_audit": "false",
            "npm_config_fund": "false",
            "npm_config_registry": "http://127.0.0.1:1",

        }
        # Fixed opaque title avoids unbudgeted automatic title-helper inference.
        return subprocess.run(
            [
                binary,
                "run",
                "--title",
                "korix-attempt",
                "--pure",
                "--format",
                "json",
                "--model",
                "local/korix-controller",
                task,
            ],
            env=env,
            cwd=home,
            stdin=subprocess.DEVNULL,
            timeout=timeout,
        ).returncode


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--binary", required=True)
    parser.add_argument("--catalog", required=True)
    parser.add_argument("--timeout", type=float, default=300)
    args = parser.parse_args()
    return run(args.binary, args.catalog, args.timeout)


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (ValueError, KeyError, OSError, subprocess.SubprocessError):
        raise SystemExit(
            "Pinned OpenCode launch stopped: invalid or unavailable controller/client configuration."
        )
