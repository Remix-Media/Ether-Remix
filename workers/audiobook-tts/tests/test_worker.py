import io
import os
import sys
import tempfile
import unittest
import wave
import zipfile
from pathlib import Path
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from epub import parse, segments, safe_path
from jobs import Jobs


def fixture(text="Bonjour. This is a lawful synthetic test.", href="c.xhtml"):
    out = io.BytesIO()
    with zipfile.ZipFile(out, "w") as z:
        z.writestr(
            "META-INF/container.xml",
            '<container><rootfiles><rootfile full-path="OEBPS/book.opf"/></rootfiles></container>',
        )
        z.writestr(
            "OEBPS/book.opf",
            f'<package><metadata><title>Test FR EN</title><creator>Test</creator><language>fr</language></metadata><manifest><item id="a" href="{href}" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="a"/></spine></package>',
        )
        z.writestr(
            "OEBPS/c.xhtml",
            "<html><head><title>Hidden</title></head><body><h1>Chapitre 1</h1><p>"
            + text
            + "</p></body></html>",
        )
    return out.getvalue()


class Fake:
    def __init__(self):
        self.calls = []

    def validate(self, *args):
        pass

    def synthesize(self, engine, voice, text, target):
        self.calls.append(text)
        with wave.open(str(target), "wb") as w:
            w.setparams((1, 2, 24000, 2400, "NONE", ""))
            w.writeframes(b"\0\0" * 2400)


class WorkerTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.engine = Fake()
        self.jobs = Jobs(self.tmp.name, self.engine)

    def tearDown(self):
        self.jobs.db.close()
        self.tmp.cleanup()

    def test_spine_and_unicode_offsets(self):
        book = parse(fixture("Écouter. " + "Bonjour " * 200))
        text = book["chapters"][0]["text"]
        self.assertNotIn("Hidden", text)
        self.assertEqual("".join(s[2] for s in segments(text)), text)
        for start, end, piece in segments(text):
            self.assertEqual(piece, text[start:end])
            self.assertLessEqual(len(piece), 600)

    def test_external_and_traversal_rejected(self):
        for value in (
            "../../../etc/passwd",
            "https://example.com/book",
            "/etc/passwd",
            "..\\secret",
        ):
            with self.assertRaises(ValueError):
                safe_path("OEBPS", value)

    def test_entity_archive_rejected(self):
        raw = io.BytesIO()
        with zipfile.ZipFile(raw, "w") as z:
            z.writestr(
                "META-INF/container.xml",
                '<!DOCTYPE x [<!ENTITY x SYSTEM "file:///etc/passwd">]><x>&x;</x>',
            )
        with self.assertRaises(Exception):
            parse(raw.getvalue())

    def test_resume_and_priority_preserve_audio(self):
        book = {
            "title": "test",
            "author": "test",
            "language": "fr",
            "chapters": [
                {"title": "A", "text": "Alpha " * 200},
                {"title": "B", "text": "Beta"},
            ],
        }
        job = self.jobs.create(b"", "piper", "test", book=book)
        self.jobs.action(job["id"], "priority", 1)
        self.jobs.process_one()
        self.assertEqual(self.engine.calls, ["Beta"])
        self.assertEqual(self.jobs.get(job["id"])["ready"], 1)
        self.jobs.db.close()
        self.jobs = Jobs(self.tmp.name, self.engine)
        while self.jobs.process_one():
            pass
        self.assertEqual(self.engine.calls.count("Beta"), 1)
        self.assertEqual(self.jobs.get(job["id"])["status"], "complete")

    def test_voice_change_keeps_old_job(self):
        job = self.jobs.create(fixture(), "piper", "one")
        self.jobs.process_one()
        other = self.jobs.clone_voice(job["id"], "piper", "two", False, 0)
        self.assertNotEqual(other["id"], job["id"])
        self.assertEqual(self.jobs.get(job["id"])["ready"], 1)
        self.assertEqual(other["ready"], 0)

    def test_remote_budget_and_restart_do_not_rebill(self):
        with patch.dict(
            os.environ,
            {
                "TTS_REMOTE_COST_PER_MILLION_CHARS": "1000",
                "TTS_REMOTE_TOTAL_BUDGET": "0.01",
            },
        ):
            job = self.jobs.create(fixture(), "compatible", "voice", True, 10)
            self.jobs.process_one()
            self.assertEqual(self.jobs.get(job["id"])["status"], "error")
            self.assertEqual(self.engine.calls, [])
        self.jobs.db.execute(
            "UPDATE jobs SET status='running' WHERE id=?", (job["id"],)
        )
        self.jobs.db.execute(
            "UPDATE segments SET status='running' WHERE job=?", (job["id"],)
        )
        self.jobs.db.commit()
        self.jobs.db.close()
        self.jobs = Jobs(self.tmp.name, self.engine)
        self.assertEqual(self.jobs.get(job["id"])["status"], "error")
        self.assertFalse(self.jobs.process_one())

    def test_remote_consent_is_bound_to_provider(self):
        with patch.dict(
            os.environ,
            {
                "TTS_REMOTE_URL": "https://first.example/v1",
                "TTS_REMOTE_MODEL": "speech",
                "TTS_REMOTE_COST_PER_MILLION_CHARS": "1",
                "TTS_REMOTE_TOTAL_BUDGET": "10",
            },
        ):
            job = self.jobs.create(fixture(), "compatible", "voice", True, 1)
            with patch.dict(
                os.environ, {"TTS_REMOTE_URL": "https://second.example/v1"}
            ):
                self.jobs.process_one()
            self.assertEqual(self.jobs.get(job["id"])["status"], "error")
            self.assertEqual(self.engine.calls, [])

    def test_pause_storage_and_cleanup(self):
        job = self.jobs.create(fixture(), "piper", "test")
        self.jobs.action(job["id"], "pause")
        self.assertFalse(self.jobs.process_one())
        self.jobs.action(job["id"], "resume")
        self.jobs.max_bytes = 1
        self.jobs.process_one()
        self.assertEqual(self.jobs.get(job["id"])["status"], "error")
        self.jobs.delete(job["id"])
        self.assertEqual(self.jobs.list(), [])

    def test_m4b_export_has_chapters(self):
        import json, subprocess, shutil

        if not shutil.which("ffmpeg"):
            self.skipTest("ffmpeg absent")
        job = self.jobs.create(fixture(), "piper", "test")
        while self.jobs.process_one():
            pass
        target = self.jobs.export(job["id"])
        result = json.loads(
            subprocess.check_output(
                ["ffprobe", "-v", "error", "-show_chapters", "-of", "json", str(target)]
            )
        )
        self.assertEqual(len(result["chapters"]), 1)


if __name__ == "__main__":
    unittest.main()
