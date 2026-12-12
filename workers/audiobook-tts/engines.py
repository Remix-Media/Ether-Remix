"""Lazy CPU engines. Remote speech requires both operator and per-job consent."""

import json
import os
import subprocess
import urllib.request
import wave
from pathlib import Path
from urllib.parse import urlsplit


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        raise ValueError("Speech redirects are disabled")


class Engines:
    def __init__(self):
        self.loaded = None
        self.key = None

    def voices(self):
        root = Path(os.getenv("TTS_VOICES", "/voices"))
        values = [
            {"engine": "piper", "voice": p.stem, "language": p.stem[:2]}
            for p in sorted(root.glob("*.onnx"))
            if p.with_suffix(".onnx.json").is_file()
        ]
        if os.getenv("TTS_KOKORO", "false") == "true":
            values += [
                {
                    "engine": "kokoro",
                    "voice": v,
                    "language": "fr" if v.startswith("f") else "en",
                }
                for v in ("ff_siwis", "af_heart", "bf_emma")
            ]
        if os.getenv("TTS_REMOTE_ENABLED", "false") == "true":
            values += [
                {
                    "engine": "compatible",
                    "voice": v.strip(),
                    "language": "fr/en",
                    "remote": True,
                }
                for v in os.getenv("TTS_REMOTE_VOICES", "").split(",")
                if v.strip()
            ]
        return values

    def validate(self, engine, voice, consent):
        if not any(
            v["engine"] == engine and v["voice"] == voice for v in self.voices()
        ):
            raise ValueError("Voice unavailable")
        if engine == "compatible" and not consent:
            raise ValueError("Explicit remote text consent required")

    def synthesize(self, engine, voice, text, target):
        if engine == "piper":
            from piper_tts import PiperVoice

            key = (engine, voice)
            if self.key != key:
                self.loaded = PiperVoice.load(
                    str(Path(os.getenv("TTS_VOICES", "/voices")) / (voice + ".onnx")),
                    use_cuda=False,
                )
                self.key = key
            with wave.open(str(target), "wb") as out:
                self.loaded.synthesize_wav(text, out)
        elif engine == "kokoro":
            import numpy as np
            import soundfile as sf
            from kokoro import KPipeline

            key = (engine, voice[0])
            if self.key != key:
                self.loaded = KPipeline(lang_code=voice[0], device="cpu", repo_id="hexgrad/Kokoro-82M")
                self.key = key
            audio = [a for _, _, a in self.loaded(text, voice=voice) if a is not None]
            if not audio:
                raise ValueError("Empty synthesis")
            sf.write(str(target), np.concatenate(audio), 24000, subtype="PCM_16")
        elif engine == "compatible":
            if os.getenv("TTS_REMOTE_ENABLED", "false") != "true":
                raise ValueError("Remote synthesis disabled")
            base = os.environ["TTS_REMOTE_URL"].rstrip("/")
            parsed = urlsplit(base)
            if (
                parsed.scheme != "https"
                or not parsed.hostname
                or parsed.username
                or parsed.query
                or parsed.fragment
            ):
                raise ValueError("HTTPS speech endpoint required")
            if not os.getenv("TTS_REMOTE_MODEL"):
                raise ValueError("Speech model required")
            payload = json.dumps(
                {
                    "model": os.environ["TTS_REMOTE_MODEL"],
                    "voice": voice,
                    "input": text,
                    "response_format": "mp3",
                }
            ).encode()
            request = urllib.request.Request(
                base + "/audio/speech",
                data=payload,
                headers={
                    "Authorization": "Bearer " + os.environ["TTS_REMOTE_KEY"],
                    "Content-Type": "application/json",
                },
            )
            raw = target.with_suffix(".mp3")
            try:
                with urllib.request.build_opener(NoRedirect).open(
                    request, timeout=90
                ) as response:
                    audio = response.read(16 * 1024 * 1024 + 1)
                    if len(audio) > 16 * 1024 * 1024:
                        raise ValueError("Speech response too large")
                    raw.write_bytes(audio)
                subprocess.run(
                    [
                        "ffmpeg",
                        "-v",
                        "error",
                        "-nostdin",
                        "-y",
                        "-i",
                        str(raw),
                        "-t",
                        "600",
                        "-ar",
                        "24000",
                        "-ac",
                        "1",
                        str(target),
                    ],
                    check=True,
                    timeout=90,
                    capture_output=True,
                )
            finally:
                raw.unlink(missing_ok=True)
        else:
            raise ValueError("Unsupported engine")
