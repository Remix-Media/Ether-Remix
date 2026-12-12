import hashlib
import io
import sys
import tempfile
import unittest
from pathlib import Path
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from bootstrap import install

class Response(io.BytesIO):
    def geturl(self): return "https://example.test/voice"

class BootstrapTests(unittest.TestCase):
    def test_hash_retry_and_cache(self):
        data=b"voice"; calls=[]
        manifest={"test":[{"name":"voice.onnx","url":"https://example.test/voice","bytes":5,"sha256":hashlib.sha256(data).hexdigest()}]}
        def opener(*args, **kwargs): calls.append(1);return Response(data)
        with tempfile.TemporaryDirectory() as root:
            path=Path(root)
            with self.assertRaises(ValueError):install("unknown",path,manifest,opener)
            with self.assertRaises(ValueError):install("test",path,manifest,lambda *a,**k:Response(b"wrong"))
            self.assertEqual(list(path.iterdir()),[])
            install("test",path,manifest,opener);install("test",path,manifest,opener)
            self.assertEqual(len(calls),1)
            self.assertEqual((path/"voice.onnx").read_bytes(),data)
