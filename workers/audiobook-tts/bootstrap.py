"""Optional first-start voice download for the standalone Compose deployment."""
import hashlib
import json
import os
import tempfile
import urllib.request
from pathlib import Path


def matches(path, item):
    if not path.is_file() or path.stat().st_size != item["bytes"]:
        return False
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest() == item["sha256"]


def install(voice, root, manifest, opener=urllib.request.urlopen):
    if voice not in manifest:
        raise ValueError("Unknown install voice")
    root.mkdir(parents=True, exist_ok=True)
    for item in manifest[voice]:
        target = root / item["name"]
        if matches(target, item):
            continue
        tmp = None
        try:
            with opener(item["url"], timeout=300) as response:
                if response.geturl().split(":", 1)[0] != "https":
                    raise ValueError("HTTPS voice download required")
                with tempfile.NamedTemporaryFile(dir=root, delete=False) as out:
                    tmp = Path(out.name)
                    remaining = item["bytes"] + 1
                    while remaining:
                        chunk = response.read(min(1024 * 1024, remaining))
                        if not chunk:
                            break
                        out.write(chunk)
                        remaining -= len(chunk)
            if not matches(tmp, item):
                raise ValueError("Voice integrity check failed")
            tmp.replace(target)
        finally:
            if tmp:
                tmp.unlink(missing_ok=True)


if __name__ == "__main__":
    manifest = json.loads(Path(__file__).with_name("models.json").read_text())
    for voice in filter(None, os.getenv("TTS_INSTALL_VOICES", "").split(",")):
        try:
            install(voice.strip(), Path(os.getenv("TTS_VOICES", "/voices")), manifest)
        except Exception:
            raise SystemExit("Voice installation failed. Check network, storage and model integrity; retry preserves valid files.")
    os.execvp("uvicorn", ["uvicorn", "server:app", "--host", "0.0.0.0", "--port", "8080", "--workers", "1", "--limit-concurrency", "16", "--no-access-log"])
