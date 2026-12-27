import io
import json
import shutil
import subprocess
import tempfile
import unittest
import wave
from pathlib import Path
from unittest.mock import patch

import captions


class CaptionsTest(unittest.TestCase):
    def test_timing_and_overlap(self):
        def cue(start, end, text="Hi"):
            return {"offsets": {"from": start, "to": end}, "text": text}

        data = {
            "transcription": [
                cue(-10, 9000),
                cue(6900, 8000),
                cue(7900, 8100, " "),
                cue(8700, 9100),
                cue(9010, 9100),
            ]
        }
        self.assertEqual(
            list(captions.timed_cues(data, 9000)),
            [cue(0, 7000), cue(7000, 8000), cue(8700, 9000)],
        )
        self.assertEqual(captions.stamp(3702003), "01:01:42,003")

    def test_order_and_price_cap(self):
        def respond(req, timeout):
            data = json.loads(req.data)
            self.assertEqual(
                data["provider"]["max_price"], {"prompt": 0, "completion": 0}
            )
            self.assertTrue(
                all(
                    m.endswith(":free") or m == "openrouter/free"
                    for m in data["models"]
                )
            )
            self.assertEqual(
                json.loads(data["messages"][1]["content"]),
                {"L001": "Hello", "L002": "Goodbye"},
            )
            value = {"L002": "Au revoir", "L001": "Bonjour"}
            return io.BytesIO(
                json.dumps(
                    {
                        "usage": {"cost": 0},
                        "choices": [{"message": {"content": json.dumps(value)}}],
                    }
                ).encode()
            )

        with (
            tempfile.TemporaryDirectory() as d,
            patch("urllib.request.build_opener") as client,
        ):
            client.return_value.open.side_effect = respond
            self.assertEqual(
                captions.translate(["Hello", "Goodbye"], "fixture", Path(d)),
                ["Bonjour", "Au revoir"],
            )

    def test_missing_lines_and_quota(self):
        with (
            tempfile.TemporaryDirectory() as d,
            patch("urllib.request.build_opener") as client,
        ):
            client.return_value.open.side_effect = lambda *a, **kw: io.BytesIO(
                b'{"choices":[{"message":{"content":"{}"}}]}'
            )
            with self.assertRaises(captions.InvalidTranslation):
                captions.translate(["Hello", "Goodbye"], "fixture", Path(d))
            self.assertEqual(client.return_value.open.call_count, 4)
            Path(d, "requests").write_text(json.dumps([captions.time.time()] * 48))
            with self.assertRaisesRegex(ValueError, "daily limit"):
                captions.translate(["Hello"], "fixture", Path(d))
            self.assertEqual(client.return_value.open.call_count, 4)

    def test_ambiguous_translation_ids(self):
        for result in (
            '{"L001":"Un", "L001":"Deux"}',
            '{"L001":"Un", "L002":"Deux"}',
        ):
            with (
                self.subTest(result=result),
                tempfile.TemporaryDirectory() as d,
                patch("urllib.request.build_opener") as client,
            ):
                client.return_value.open.return_value = io.BytesIO(
                    json.dumps({"choices": [{"message": {"content": result}}]}).encode()
                )
                with self.assertRaises(captions.InvalidTranslation):
                    captions.request_translation(["One"], "fixture", Path(d))

    @unittest.skipUnless(shutil.which("ffmpeg"), "FFmpeg unavailable")
    def test_delayed_audio_keeps_video_timing(self):
        with tempfile.TemporaryDirectory() as d:
            base = Path(d)
            video = base / "movie.mkv"
            subprocess.run(
                [
                    "ffmpeg",
                    "-loglevel",
                    "error",
                    "-f",
                    "lavfi",
                    "-i",
                    "color=c=black:s=16x16:d=3",
                    "-itsoffset",
                    "1",
                    "-f",
                    "lavfi",
                    "-i",
                    "sine=frequency=340:duration=2:sample_rate=16000",
                    "-c:v",
                    "ffv1",
                    "-c:a",
                    "pcm_s16le",
                    str(video),
                ],
                check=True,
                timeout=15,
            )
            job = {
                "test": True,
                "id": "a" * 64,
                "url": str(video),
                "ffmpeg": "ffmpeg",
                "cache": d,
            }
            (base / "router.key").write_text("fixture")

            def transcribe(cmd, **kwargs):
                with wave.open(cmd[cmd.index("-f") + 1], "rb") as wav:
                    raw = wav.readframes(wav.getnframes())
                start = next(i for i, sample in enumerate(raw) if sample) // 32
                result = {
                    "result": {"language": "fr"},
                    "transcription": [
                        {"offsets": {"from": start, "to": start + 500}, "text": "Test"}
                    ],
                }
                Path(cmd[cmd.index("-of") + 1] + ".json").write_text(json.dumps(result))

            with (
                patch("os.umask"),
                patch.object(captions, "root", base / "voice"),
                patch.object(captions.sys, "stdin", io.StringIO(json.dumps(job))),
                patch("subprocess.run", side_effect=transcribe),
            ):
                captions.run()
            srt = (base / (job["id"] + ".srt")).read_text()
            self.assertIn("00:00:01,000 --> 00:00:01,500", srt)

    def test_missing_chunk_never_reuses_previous_transcript(self):
        with tempfile.TemporaryDirectory() as d:
            base = Path(d)
            (base / "router.key").write_text("fixture")
            job = {"test": True, "id": "a" * 64, "url": "fixture", "ffmpeg": "ffmpeg"}
            runs = 0

            def transcribe(cmd, **kwargs):
                nonlocal runs
                runs += 1
                if runs == 1:
                    result = {
                        "result": {"language": "fr"},
                        "transcription": [
                            {"offsets": {"from": 0, "to": 500}, "text": "Test"}
                        ],
                    }
                    Path(cmd[cmd.index("-of") + 1] + ".json").write_text(
                        json.dumps(result)
                    )

            with (
                patch.object(captions, "root", base / "voice"),
                patch("subprocess.Popen") as source,
                patch("subprocess.run", side_effect=transcribe),
            ):
                source.return_value.stdout.read.side_effect = [
                    bytes(32000),
                    bytes(32000),
                    b"",
                ]
                source.return_value.wait.return_value = 0
                with self.assertRaises(FileNotFoundError):
                    captions.transcribe(job, base)
            self.assertEqual(runs, 2)
            self.assertFalse((base / (job["id"] + ".srt")).exists())
