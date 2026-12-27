import io
import json
import tempfile
import unittest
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
