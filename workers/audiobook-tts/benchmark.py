"""Run inside the deployed worker: python benchmark.py piper VOICE fr|en."""

import json
import platform
import resource
import sys
import tempfile
import time
import wave
from pathlib import Path
from engines import Engines

if __name__ == "__main__":
    if len(sys.argv) != 4 or sys.argv[3] not in ("fr", "en"):
        raise SystemExit("Usage: python benchmark.py piper|kokoro VOICE fr|en")
    engine, voice, language = sys.argv[1:]
    if engine not in ("piper", "kokoro"):
        raise SystemExit("Local engines only")
    samples = {
        "fr": "Le matin se levait sur le jardin. Une lumière douce traversait les branches. Nous avons ouvert le livre et commencé notre voyage, une page après l'autre. Ce texte original sert uniquement à mesurer une voix de synthèse.",
        "en": "Morning light entered the garden. A gentle breeze moved between the branches. We opened the book and began our journey, one page at a time. This original text is used only to measure a synthetic voice.",
    }
    engines = Engines()
    engines.validate(engine, voice, False)
    results = []
    with tempfile.TemporaryDirectory() as folder:
        for trial in ("cold", "warm"):
            path = Path(folder) / (trial + ".wav")
            cpu = time.process_time()
            started = time.monotonic()
            engines.synthesize(engine, voice, samples[language], path)
            elapsed = time.monotonic() - started
            cpu_elapsed = time.process_time() - cpu
            with wave.open(str(path), "rb") as audio:
                duration = audio.getnframes() / audio.getframerate()
            results.append(
                {
                    "trial": trial,
                    "wallSeconds": elapsed,
                    "cpuSeconds": cpu_elapsed,
                    "audioSeconds": duration,
                    "audioSecondsPerWallSecond": duration / elapsed,
                    "peakRSSKiB": resource.getrusage(resource.RUSAGE_SELF).ru_maxrss,
                }
            )
    print(
        json.dumps(
            {
                "engine": engine,
                "voice": voice,
                "language": language,
                "machine": platform.machine(),
                "python": platform.python_version(),
                "samples": results,
            },
            indent=2,
        )
    )
