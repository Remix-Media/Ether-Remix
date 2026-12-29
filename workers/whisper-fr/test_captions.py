import io
import json
import os
import shutil
import subprocess
import tempfile
import unittest
import wave
from pathlib import Path
from unittest.mock import patch

import captions


class CaptionsTest(unittest.TestCase):
    @staticmethod
    def translation(lines):
        body = {"choices": [{"message": {"content": json.dumps(lines)}}]}
        return io.BytesIO(json.dumps(body).encode())

    def test_srt_text_keeps_comparisons_and_blocks_markup(self):
        line = "Toi & moi\n\n2 < 3 et 5 > 4 <i>texte</i> &lt; <00:01.000>"
        expected = "Toi & moi 2 < 3 et 5 > 4 &lt;i>texte&lt;/i> &amp;lt; &lt;00:01.000>"
        with (
            tempfile.TemporaryDirectory() as d,
            patch("urllib.request.build_opener") as client,
            patch.object(captions, "recognize") as recognize,
        ):
            base = Path(d)
            client.return_value.open.return_value = self.translation(
                {"L001": line, "L002": "00:00:00,000 --> 00:01:00,000"}
            )
            self.assertEqual(
                captions.request_translation(["One", "Two"], "fixture", base),
                [expected, None],
            )
            recognize.return_value = (
                "fr",
                [{"offsets": {"from": 0, "to": 500}, "text": line + " -->"}],
            )
            parts = []
            captions.process_chunk(b"audio", d, 0, 0, parts, base / "state", "fixture")
            self.assertEqual(parts[0]["rows"], [[0, 500, expected + " --&gt;"]])
            self.assertEqual(client.return_value.open.call_count, 1)

    def test_loopback_input_only_allows_standalone_media(self):
        with (
            tempfile.TemporaryDirectory() as d,
            patch.object(captions, "root", Path(d, "voice")),
            patch("subprocess.Popen") as source,
        ):
            base = Path(d)
            (base / "router.key").write_text("fixture")
            job = {
                "url": "http://127.0.0.1:1234/src/session/token?background=1",
                "id": "a" * 64,
            }
            source.return_value.stdout.read.return_value = b""
            source.return_value.stderr = io.BytesIO(
                b"[in#0/wav @ 0xabcd] Error during demuxing: Input/output error\n"
            )
            source.return_value.wait.return_value = 1
            with self.assertRaisesRegex(ValueError, "incomplete"):
                captions.transcribe(job, base)
            cmd = source.call_args.args[0]
            opts = cmd[: cmd.index("-i")]
            self.assertEqual(opts[opts.index("-protocol_whitelist") + 1], "http,tcp")
            formats = set(opts[opts.index("-format_whitelist") + 1].split(","))
            self.assertTrue({"matroska", "mov", "mp4"} <= formats)
            self.assertFalse({"hls", "dash", "concat"} & formats)

    def test_interrupted_loopback_never_publishes_partial_audio(self):
        # FFmpeg can return success even when a loopback HTTP response
        # ends early. Do not send the truncated final chunk to Whisper.
        with (
            tempfile.TemporaryDirectory() as d,
            patch.object(captions, "root", Path(d, "voice")),
            patch("subprocess.Popen") as source,
            patch.object(captions, "recognize") as recognize,
        ):
            base = Path(d)
            (base / "router.key").write_text("fixture")
            job = {"url": "http://127.0.0.1:1234/src/session/token", "id": "a" * 64}
            recognize.return_value = (
                "fr",
                [{"offsets": {"from": 0, "to": 500}, "text": "Test"}],
            )
            for diagnostic, status in (
                (
                    b"[http @ 0x1234] Stream ends prematurely at 32100, should be 64000",
                    0,
                ),
                (
                    b"[in#0/wav @ 0xabcd] Error during demuxing: Connection reset by peer",
                    1,
                ),
            ):
                with self.subTest(diagnostic=diagnostic):
                    source.return_value.stdout = io.BytesIO(bytes(32000))
                    source.return_value.stderr = io.BytesIO(
                        b"x" * 8192 + b"\n" + diagnostic + b"\n"
                    )
                    source.return_value.wait.return_value = status
                    with self.assertRaises(captions.SourceInterrupted):
                        captions.transcribe(job, base)
                    self.assertFalse((base / (job["id"] + ".srt")).exists())
                    recognize.assert_not_called()

    @unittest.skipUnless(shutil.which("ffmpeg"), "FFmpeg unavailable")
    def test_playlist_disguised_as_movie_cannot_open_another_input(self):
        with tempfile.TemporaryDirectory() as d:
            base = Path(d)
            (base / "router.key").write_text("fixture")
            with wave.open(str(base / "clip.wav"), "wb") as w:
                w.setparams((1, 2, 16000, 0, "NONE", ""))
                w.writeframes(bytes(32000))
            movie = base / "movie.mkv"
            movie.write_text("ffconcat version 1.0\nfile 'clip.wav'\n")
            job = {"test": True, "url": str(movie), "id": "a" * 64, "ffmpeg": "ffmpeg"}
            with (
                patch.object(captions, "root", base / "voice"),
                patch.object(captions, "recognize") as recognize,
                self.assertRaisesRegex(ValueError, "incomplete"),
            ):
                recognize.return_value = ("fr", [])
                captions.transcribe(job, base)
            self.assertEqual(recognize.call_count, 0)
            self.assertFalse((base / (job["id"] + ".srt")).exists())

    def test_long_movie_resumes_across_daily_quota(self):
        # 49 three-minute chunks with a single cue apiece. All media and
        # translation requests are local fixtures.
        with (
            tempfile.TemporaryDirectory() as d,
            patch("os.umask"),
            patch.object(captions, "root", Path(d, "voice")),
            patch("subprocess.Popen") as source,
            patch.object(captions, "recognize") as recognize,
            patch("urllib.request.build_opener") as client,
        ):
            base = Path(d)
            (base / "router.key").write_text("private-key")
            job = {
                "test": True,
                "id": "a" * 64,
                "cache": d,
                "url": "private-url",
                "ffmpeg": "fixture",
            }
            dst = base / (job["id"] + ".srt")
            chunk = bytes(180 * 32000)
            now = captions.time.time()
            recognize.return_value = (
                "en",
                [{"offsets": {"from": 0, "to": 500}, "text": "private-original"}],
            )
            source.return_value.wait.return_value = 0
            source.return_value.stderr.readline.return_value = b""
            http = client.return_value.open
            http.side_effect = lambda *a, **k: self.translation({"L001": "Bonjour"})

            def run(at, length=49):
                source.return_value.stdout.read.side_effect = [chunk] * length + [b""]
                with (
                    patch.object(captions.sys, "stdin", io.StringIO(json.dumps(job))),
                    patch("time.time", return_value=at),
                ):
                    captions.run()

            with self.assertRaisesRegex(ValueError, "daily limit"):
                run(now)
            self.assertEqual(http.call_count, 48)
            self.assertFalse(dst.exists())
            (state,) = base.glob(".progress-*")
            self.assertEqual(state.stat().st_mode & 0o777, 0o600)
            self.assertNotIn(b"private-", state.read_bytes())
            self.assertEqual(len(json.loads((base / "requests").read_bytes())), 48)
            for retry in (now - 1, now + 86399):
                with self.assertRaisesRegex(ValueError, "daily limit"):
                    run(retry)
            self.assertEqual(source.call_count, 1)
            with self.assertRaisesRegex(ValueError, "incomplete"):
                run(now + 86401, length=47)
            self.assertFalse(dst.exists())
            self.assertEqual(http.call_count, 48)
            run(now + 86401)
            self.assertEqual(http.call_count, 49)
            self.assertEqual(recognize.call_count, 50)
            srt = dst.read_text()
            self.assertEqual(srt.count("Bonjour"), 49)
            self.assertIn("49\n02:24:00,000 --> 02:24:00,500\nBonjour", srt)
            self.assertFalse(state.exists())

    def test_partial_batch_saves_only_validated_lines(self):
        with (
            tempfile.TemporaryDirectory() as d,
            patch.object(captions, "recognize") as recognize,
            patch("urllib.request.build_opener") as client,
        ):
            base = Path(d)
            state = base / (".progress-" + "a" * 64 + ".state")
            now = captions.time.time()
            (base / "requests").write_text(json.dumps([now] * 47))
            recognize.return_value = (
                "en",
                [
                    {"offsets": {"from": 0, "to": 100}, "text": "One"},
                    {"offsets": {"from": 100, "to": 200}, "text": "Two"},
                ],
            )
            http = client.return_value.open
            http.side_effect = [
                self.translation({"L001": "Un"}),
                self.translation({"L001": "Deux"}),
            ]
            with self.assertRaisesRegex(ValueError, "daily limit"):
                captions.process_chunk(b"audio", d, 0, 0, [], state, "fixture")
            other = base / (".progress-" + "b" * 64 + ".state")
            other.write_bytes(state.read_bytes())
            other.chmod(0o600)
            with self.assertRaisesRegex(ValueError, "damaged"):
                captions.read_progress(other)
            with patch("time.time", return_value=now + 86401):
                parts = captions.read_progress(state)
                captions.process_chunk(b"audio", d, 0, 0, parts, state, "fixture")
            sent = json.loads(http.call_args.args[0].data)["messages"][1]["content"]
            self.assertEqual(json.loads(sent), {"L001": "Two"})
            self.assertEqual(parts[0]["rows"], [[0, 100, "Un"], [100, 200, "Deux"]])
            # Same release ID with different audio must not reuse stale cues.
            recognize.return_value = (
                "fr",
                [{"offsets": {"from": 0, "to": 200}, "text": "Autre"}],
            )
            captions.process_chunk(b"other", d, 0, 0, parts, state, "fixture")
            self.assertEqual(parts[0]["rows"], [[0, 200, "Autre"]])
            os.utime(other, (0, 0))
            captions.clean_progress(base)
            self.assertFalse(other.exists())
            self.assertTrue(state.exists())
            self.assertTrue((base / "requests").exists())

    def test_interrupted_checkpoint_preserves_previous_batch(self):
        with tempfile.TemporaryDirectory() as d:
            base = Path(d)
            state = base / (".progress-" + "c" * 64 + ".state")
            saved = [{"rows": [[0, 100, "Bonjour"]]}]
            captions.save_progress(state, saved)
            with (
                patch.object(Path, "replace", side_effect=OSError("interrupted")),
                self.assertRaises(OSError),
            ):
                captions.save_progress(state, saved + [{"rows": []}])
            self.assertEqual(captions.read_progress(state), saved)
            captions.clean_progress(base)
            self.assertEqual(list(base.iterdir()), [state])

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
                    bytes(180 * 32000),
                    bytes(32000),
                    b"",
                ]
                source.return_value.stderr.readline.return_value = b""
                source.return_value.wait.return_value = 0
                with self.assertRaises(FileNotFoundError):
                    captions.transcribe(job, base)
            self.assertEqual(runs, 2)
            self.assertFalse((base / (job["id"] + ".srt")).exists())
