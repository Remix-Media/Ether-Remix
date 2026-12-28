import asyncio
import hmac
import os
import threading
from urllib.parse import urlsplit
from contextlib import asynccontextmanager
from fastapi import FastAPI, Request, HTTPException, Depends
from fastapi.responses import FileResponse, JSONResponse
from pydantic import BaseModel, Field
from jobs import JobIDConflict, Jobs
from epub import MAX_UPLOAD

TOKEN = os.getenv("TTS_TOKEN", "")
if len(TOKEN) < 32:
    raise RuntimeError("Set TTS_TOKEN to a random secret of at least 32 characters")
JOBS = Jobs(os.getenv("TTS_DATA", "/data"))


@asynccontextmanager
async def lifespan(app):
    thread = threading.Thread(target=JOBS.run, daemon=True)
    thread.start()
    yield
    JOBS.stop.set()
    JOBS.wake.set()
    thread.join(timeout=10)


async def authenticate(request: Request):
    if not hmac.compare_digest(
        request.headers.get("authorization", ""), "Bearer " + TOKEN
    ):
        raise HTTPException(401, "Authentication required")


app = FastAPI(
    lifespan=lifespan,
    dependencies=[Depends(authenticate)],
    docs_url=None,
    redoc_url=None,
    openapi_url=None,
)


@app.middleware("http")
async def headers(request, call_next):
    response = await call_next(request)
    response.headers["Cache-Control"] = "no-store"
    response.headers["X-Content-Type-Options"] = "nosniff"
    return response


@app.exception_handler(ValueError)
async def invalid(request, exc):
    return JSONResponse({"detail": str(exc)}, status_code=400)


@app.exception_handler(KeyError)
async def missing(request, exc):
    return JSONResponse({"detail": "Job not found"}, status_code=404)


@app.get("/health")
def health():
    return {
        "ok": True,
        "version": 1,
        "voices": JOBS.engines.voices(),
        "storageBytes": JOBS.usage(),
        "storageLimitBytes": JOBS.max_bytes,
        "remoteEnabled": os.getenv("TTS_REMOTE_ENABLED") == "true",
        "remoteProvider": urlsplit(os.getenv("TTS_REMOTE_URL", "")).hostname or "",
        "remoteModel": os.getenv("TTS_REMOTE_MODEL", ""),
    }


@app.get("/jobs")
def listing():
    return JOBS.list()


@app.get("/jobs/{ident}")
def get(ident: str):
    return JOBS.get(ident)


@app.api_route("/local/reservations/{ident}", methods=["PUT", "DELETE"], status_code=204)
def reservation(ident: str, request: Request):
    if not getattr(request.app.state, "remix_local", False):
        raise HTTPException(404, "Local worker required")
    try:
        JOBS.reserve_piper(ident, retire=request.method == "DELETE")
    except JobIDConflict as exc:
        raise HTTPException(409, "Job ID unavailable") from exc


@app.post("/jobs")
async def create(
    request: Request,
    engine: str = "piper",
    voice: str = "",
    remoteConsent: bool = False,
    budget: float = 0,
):
    identifiers = request.headers.getlist("X-Remix-Job-ID")
    if identifiers and (
        len(identifiers) != 1 or not getattr(request.app.state, "remix_local", False)
    ):
        raise HTTPException(400, "A single job ID is allowed only on the local worker")
    requested_id = identifiers[0] if identifiers else None
    data = bytearray()
    async for chunk in request.stream():
        data.extend(chunk)
        if len(data) > MAX_UPLOAD:
            raise HTTPException(413, "EPUB exceeds 25 MiB")
    try:
        job = await asyncio.to_thread(
            JOBS.create, bytes(data), engine, voice, remoteConsent, budget,
            requested_id=requested_id,
        )
        if requested_id is not None:
            # The acknowledgement must fit even when the full segment list is large.
            return {key: job[key] for key in ("id", "engine", "voice")}
        return job
    except JobIDConflict as exc:
        raise HTTPException(409, "Job ID already used") from exc
    except (ValueError, KeyError):
        raise
    except Exception:
        raise HTTPException(400, "Unreadable EPUB")


class Action(BaseModel):
    action: str
    chapter: int | None = None


@app.post("/jobs/{ident}/action")
def action(ident: str, body: Action):
    return JOBS.action(ident, body.action, body.chapter)


class Voice(BaseModel):
    engine: str = "piper"
    voice: str
    remoteConsent: bool = False
    budget: float = Field(default=0, ge=0)


@app.post("/jobs/{ident}/voice")
def voice(ident: str, body: Voice):
    return JOBS.clone_voice(
        ident, body.engine, body.voice, body.remoteConsent, body.budget
    )


@app.post("/preview")
def preview(body: Voice):
    # Fixed text prevents the preview route from bypassing EPUB text limits or consent.
    text = (
        "Bonjour. Ceci est une voix de synthèse. Hello. This is an AI-generated voice."
    )
    return JOBS.create(
        b"",
        body.engine,
        body.voice,
        body.remoteConsent,
        body.budget,
        {
            "title": "Voice preview",
            "author": "",
            "language": "fr/en",
            "chapters": [{"title": "Preview", "text": text}],
        },
    )


@app.get("/jobs/{ident}/segments/{idx}")
def audio(ident: str, idx: int):
    job = JOBS.get(ident)
    if (
        idx < 0
        or idx >= len(job["segments"])
        or job["segments"][idx]["status"] != "ready"
    ):
        raise HTTPException(409, "Segment not ready")
    return FileResponse(JOBS.root / ident / (str(idx) + ".wav"), media_type="audio/wav")


@app.post("/jobs/{ident}/export")
def export(ident: str):
    JOBS.export(ident)
    return {"ok": True}


@app.get("/jobs/{ident}/export")
def download(ident: str):
    job = JOBS.get(ident)
    if not job["exportReady"]:
        raise HTTPException(409, "Export not ready")
    return FileResponse(
        JOBS.root / ident / "book.m4b", media_type="audio/mp4", filename="audiobook.m4b"
    )


@app.delete("/jobs/{ident}")
def delete(ident: str):
    JOBS.delete(ident)
    return {"ok": True}
