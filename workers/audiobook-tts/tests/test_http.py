import os
import tempfile
import unittest
from unittest.mock import patch
from test_worker import Fake, fixture
from engines import Engines
from fastapi.testclient import TestClient


class HTTPTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.TemporaryDirectory()
        cls.env = patch.dict(
            os.environ, {"TTS_TOKEN": "test-only-token-" * 3, "TTS_DATA": cls.tmp.name}
        )
        cls.env.start()
        import server

        cls.server = server
        cls.client = TestClient(server.app)
        server.JOBS.engines = Fake()

    @classmethod
    def tearDownClass(cls):
        cls.server.JOBS.db.close()
        cls.env.stop()
        cls.tmp.cleanup()

    def test_auth_and_no_query_tokens(self):
        self.assertEqual(self.client.get("/jobs").status_code, 401)
        self.assertEqual(
            self.client.get("/jobs?token=" + os.environ["TTS_TOKEN"]).status_code, 401
        )

    def test_upload_and_early_segment(self):
        h = {"Authorization": "Bearer " + os.environ["TTS_TOKEN"]}
        r = self.client.post("/jobs?voice=test", content=fixture(), headers=h)
        self.assertEqual(r.status_code, 200)
        ident = r.json()["id"]
        self.server.JOBS.process_one()
        r = self.client.get(f"/jobs/{ident}/segments/0", headers=h)
        self.assertEqual(r.status_code, 200)
        self.assertTrue(r.content.startswith(b"RIFF"))
        self.assertEqual(self.client.get(f"/jobs/{ident}/segments/0").status_code, 401)

    def test_remote_requires_operator_and_job_consent(self):
        engines = Engines()
        with patch.dict(
            os.environ, {"TTS_REMOTE_ENABLED": "false", "TTS_REMOTE_VOICES": "alloy"}
        ):
            with self.assertRaises(ValueError):
                engines.validate("compatible", "alloy", True)
        with patch.dict(
            os.environ, {"TTS_REMOTE_ENABLED": "true", "TTS_REMOTE_VOICES": "alloy"}
        ):
            with self.assertRaises(ValueError):
                engines.validate("compatible", "alloy", False)
            engines.validate("compatible", "alloy", True)
