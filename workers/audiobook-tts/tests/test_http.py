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
        self.assertRegex(ident, r"^[a-f0-9]{32}$")
        self.assertIn("segments", r.json())
        self.server.JOBS.process_one()
        r = self.client.get(f"/jobs/{ident}/segments/0", headers=h)
        self.assertEqual(r.status_code, 200)
        self.assertTrue(r.content.startswith(b"RIFF"))
        self.assertEqual(self.client.get(f"/jobs/{ident}/segments/0").status_code, 401)

    def test_local_reservations_fence_delayed_uploads(self):
        ident, other = "ca" * 16, "db" * 16
        auth = {"Authorization": "Bearer " + os.environ["TTS_TOKEN"]}
        path = "/local/reservations/"
        self.assertEqual(self.client.put(path + ident, headers=auth).status_code, 404)
        with patch.object(self.server.app.state, "remix_local", True, create=True):
            self.assertEqual(self.client.put(path + ident).status_code, 401)
            self.assertEqual(self.client.put(path + "bad", headers=auth).status_code, 400)
            self.assertEqual(self.client.delete(path + ident, headers=auth).status_code, 409)
            for key, accepted in [(ident, False), (other, True)]:
                self.assertEqual(self.client.put(path + key, headers=auth).status_code, 204)
                self.assertEqual(self.client.put(path + key, headers=auth).status_code, 409)
                if not accepted:
                    for _ in range(2):
                        self.assertEqual(self.client.delete(path + key, headers=auth).status_code, 204)
                result = self.client.post(
                    "/jobs?voice=test", content=fixture(),
                    headers={**auth, "X-Remix-Job-ID": key},
                )
                self.assertEqual(result.status_code, 200 if accepted else 409)
                if accepted:
                    self.assertEqual(self.client.delete(path + key, headers=auth).status_code, 409)
                    self.server.JOBS.delete(key)
                    self.assertEqual(self.client.delete(path + key, headers=auth).status_code, 409)

    def test_local_ack_does_not_reload_an_accepted_job(self):
        ident = "f1" * 16
        auth = {"Authorization": "Bearer " + os.environ["TTS_TOKEN"]}
        with patch.object(self.server.app.state, "remix_local", True, create=True):
            reservation = "/local/reservations/" + ident
            self.assertEqual(self.client.put(reservation, headers=auth).status_code, 204)
            with patch.object(self.server.JOBS, "get", side_effect=OSError("read failed")):
                reply = self.client.post(
                    "/jobs?voice=test",
                    content=fixture(),
                    headers={**auth, "X-Remix-Job-ID": ident},
                )
            jobs = [job for job in self.server.JOBS.list() if job["id"] == ident]
            self.assertEqual(len(jobs), 1)
            self.assertEqual(reply.status_code, 200)
            self.assertEqual(reply.json(), {"id": ident, "engine": "piper", "voice": "test"})
            self.assertEqual(self.client.delete(reservation, headers=auth).status_code, 409)
            self.server.JOBS.delete(ident)

    def test_job_id_only_on_local_piper(self):
        ident = "0123456789abcdef" * 2
        auth = {"Authorization": "Bearer " + os.environ["TTS_TOKEN"]}
        header = "X-Remix-Job-ID"

        def post(value, query="", duplicate=False):
            headers = list(auth.items()) + [(header, value)]
            if duplicate:
                headers.append((header, value))
            return self.client.post(
                "/jobs?voice=test" + query, content=fixture(), headers=headers
            )

        # A caller cannot turn the standalone HTTP server into the local worker.
        self.assertEqual(post(ident).status_code, 400)
        with patch.object(self.server.app.state, "remix_local", True, create=True):
            for value in (
                "", ident.upper(), ident[:-1], ident + "1", "../" + ident, "g" * 32
            ):
                with self.subTest(value=value):
                    self.assertEqual(post(value).status_code, 400)
            self.assertEqual(post(ident, duplicate=True).status_code, 400)
            for query in ("&engine=kokoro", "&engine=compatible", "&remoteConsent=true"):
                self.assertEqual(post(ident, query).status_code, 400)
            self.assertEqual(
                self.client.get(f"/jobs/{ident}", headers=auth).status_code, 404
            )
            reply = post(ident, "&engine=piper&remoteConsent=false")
            self.assertEqual(reply.status_code, 200)
            self.assertEqual(
                reply.json(), {"id": ident, "engine": "piper", "voice": "test"}
            )
            self.assertEqual(post(ident).status_code, 409)
            job = self.client.get(f"/jobs/{ident}", headers=auth).json()
            self.assertEqual(
                (job["id"], job["engine"], job["voice"]), (ident, "piper", "test")
            )
            self.assertEqual(
                self.client.delete(f"/jobs/{ident}", headers=auth).status_code, 200
            )
            self.assertEqual(post(ident).status_code, 409)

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
