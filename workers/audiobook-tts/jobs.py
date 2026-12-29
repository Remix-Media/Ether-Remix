"""One synthesis lane, durable segments and conservative remote reservations."""

import gc
import json
import hashlib
import math
import os
import re
import shutil
import sqlite3
import subprocess
import threading
import time
import uuid
import wave
from pathlib import Path
from epub import parse, segments
from engines import Engines


def remote_fingerprint():
    value = (
        os.getenv("TTS_REMOTE_URL", "").rstrip("/")
        + "\n"
        + os.getenv("TTS_REMOTE_MODEL", "")
    )
    return hashlib.sha256(value.encode()).hexdigest()


class JobIDConflict(ValueError):
    """The ID already belongs to a job, a retired job or an existing folder."""


class Jobs:
    def __init__(self, root, engines=None):
        self.root = Path(root)
        self.root.mkdir(parents=True, exist_ok=True)
        self.lock = threading.RLock()
        self.engines = engines or Engines()
        self.wake = threading.Event()
        self.stop = threading.Event()
        self.max_bytes = int(os.getenv("TTS_MAX_STORAGE_MB", "4096")) * 1024 * 1024
        self.db = sqlite3.connect(self.root / "jobs.sqlite", check_same_thread=False)
        self.db.row_factory = sqlite3.Row
        self.db.executescript("""
        PRAGMA journal_mode=WAL;
        CREATE TABLE IF NOT EXISTS jobs(id TEXT PRIMARY KEY,title TEXT,author TEXT,language TEXT,engine TEXT,voice TEXT,consent INTEGER,status TEXT,created REAL,updated REAL,budget REAL,spent REAL DEFAULT 0,error TEXT DEFAULT '',remote_fingerprint TEXT NOT NULL DEFAULT '');
        CREATE TABLE IF NOT EXISTS job_ids(id TEXT PRIMARY KEY) WITHOUT ROWID;
        INSERT OR IGNORE INTO job_ids(id) SELECT id FROM jobs;
        CREATE TABLE IF NOT EXISTS segments(job TEXT,idx INTEGER,chapter INTEGER,title TEXT,text TEXT,start INTEGER,end INTEGER,status TEXT,duration REAL DEFAULT 0,priority INTEGER DEFAULT 0,PRIMARY KEY(job,idx));
        CREATE TABLE IF NOT EXISTS ledger(id INTEGER PRIMARY KEY CHECK(id=1),reserved REAL NOT NULL);
        INSERT OR IGNORE INTO ledger VALUES(1,0);
        """)
        # Older IDs include completed and deleted jobs. Never treat those as
        # unused reservations when upgrading a local installation.
        if "state" not in {r[1] for r in self.db.execute("PRAGMA table_info(job_ids)")}:
            self.db.execute(
                "ALTER TABLE job_ids ADD COLUMN state TEXT NOT NULL DEFAULT 'used'"
            )
        if "remote_fingerprint" not in {
            r[1] for r in self.db.execute("PRAGMA table_info(jobs)")
        }:
            self.db.execute(
                "ALTER TABLE jobs ADD COLUMN remote_fingerprint TEXT NOT NULL DEFAULT ''"
            )
        # An interrupted remote request may have been billed. Do not retry it silently.
        self.db.execute(
            "UPDATE jobs SET status='error',error='Remote request interrupted; inspect billing before retry' WHERE engine='compatible' AND id IN (SELECT job FROM segments WHERE status='running')"
        )
        self.db.execute("UPDATE segments SET status='pending' WHERE status='running'")
        self.db.commit()

    def usage(self):
        return sum(p.stat().st_size for p in self.root.rglob("*") if p.is_file())

    def capacity(self, extra=20 * 1024 * 1024):
        if (
            self.usage() + extra > self.max_bytes
            or shutil.disk_usage(self.root).free < extra + 64 * 1024 * 1024
        ):
            raise ValueError(
                "Storage limit reached; clean completed jobs or increase quota"
            )

    def rate(self):
        rate = float(os.getenv("TTS_REMOTE_COST_PER_MILLION_CHARS", "0"))
        if not math.isfinite(rate) or rate <= 0:
            raise ValueError(
                "Positive conservative character price required for remote engine"
            )
        return rate / 1_000_000

    def reserve_piper(self, ident, *, retire):
        if not re.fullmatch(r"[a-f0-9]{32}", ident):
            raise ValueError("Invalid local Piper job ID")
        with self.lock, self.db:
            if retire:
                # A delayed upload and this retirement compete for the same
                # row. Only a never-used ID may be retired, even after cleanup.
                changed = self.db.execute(
                    "UPDATE job_ids SET state='retired' WHERE id=? "
                    "AND state IN ('reserved','retired')", (ident,)
                )
            else:
                changed = self.db.execute(
                    "INSERT OR IGNORE INTO job_ids(id,state) VALUES(?,'reserved')",
                    (ident,),
                )
            if changed.rowcount != 1:
                raise JobIDConflict("Unknown or unavailable job reservation")

    def create(
        self, data, engine, voice, consent=False, budget=0, book=None, *, requested_id=None
    ):
        if requested_id is not None and (
            engine != "piper"
            or consent is not False
            or not isinstance(requested_id, str)
            or not re.fullmatch(r"[a-f0-9]{32}", requested_id)
        ):
            raise ValueError("Invalid local Piper job ID or settings")
        self.engines.validate(engine, voice, consent)
        book = book or parse(data)
        if engine == "compatible":
            estimate = sum(len(c["text"]) for c in book["chapters"]) * self.rate()
            if not math.isfinite(budget) or budget <= 0 or estimate > budget:
                raise ValueError("Estimated character cost exceeds job budget")
        with self.lock:
            if self.db.execute("SELECT COUNT(*) FROM jobs").fetchone()[0] >= 100:
                raise ValueError("100 job limit; clean old jobs")
            self.capacity(
                len(data) + sum(len(c["text"].encode()) for c in book["chapters"]) * 2
            )
            ident = requested_id if requested_id is not None else uuid.uuid4().hex
            now = time.time()
            with self.db:
                # Keep only the opaque ID after cleanup. A delayed request
                # must never recreate a deleted job under its old identity.
                reserved = self.db.execute(
                    "INSERT INTO job_ids(id,state) VALUES(?,'used') "
                    "ON CONFLICT(id) DO UPDATE SET state='used' "
                    "WHERE job_ids.state='reserved'", (ident,)
                )
                if reserved.rowcount != 1:
                    raise JobIDConflict("Job ID already used")
                self.db.execute(
                    "INSERT INTO jobs(id,title,author,language,engine,voice,consent,status,created,updated,budget,remote_fingerprint) VALUES(?,?,?,?,?,?,?,'queued',?,?,?,?)",
                    (
                        ident,
                        book["title"],
                        book["author"],
                        book["language"],
                        engine,
                        voice,
                        int(consent),
                        now,
                        now,
                        budget,
                        remote_fingerprint() if engine == "compatible" else "",
                    ),
                )
                idx = 0
                for chapter, c in enumerate(book["chapters"]):
                    for start, end, text in segments(c["text"]):
                        self.db.execute(
                            "INSERT INTO segments(job,idx,chapter,title,text,start,end,status) VALUES(?,?,?,?,?,?,?,'pending')",
                            (ident, idx, chapter, c["title"], text, start, end),
                        )
                        idx += 1
                # Exclusive creation before commit also rejects existing files
                # and symlinks. A conflict rolls back the job and its segments.
                try:
                    (self.root / ident).mkdir()
                except FileExistsError as exc:
                    raise JobIDConflict("Job ID already used") from exc
            self.wake.set()
            if requested_id is not None:
                # The transaction already committed. A second read of every
                # segment could fail and report a refusal for an accepted job.
                return {"id": ident, "engine": engine, "voice": voice}
            return self.get(ident)

    def get(self, ident):
        with self.lock:
            row = self.db.execute("SELECT * FROM jobs WHERE id=?", (ident,)).fetchone()
            if not row:
                raise KeyError(ident)
            job = dict(row)
            job["segments"] = [
                dict(x)
                for x in self.db.execute(
                    "SELECT idx,chapter,title,text,start,end,status,duration FROM segments WHERE job=? ORDER BY idx",
                    (ident,),
                )
            ]
            job["ready"] = sum(s["status"] == "ready" for s in job["segments"])
            job["total"] = len(job["segments"])
            job["exportReady"] = (self.root / ident / "book.m4b").is_file()
            return job

    def list(self):
        with self.lock:
            rows = self.db.execute(
                "SELECT id,title,engine,voice,status,created,updated,spent,budget,error FROM jobs ORDER BY created DESC"
            ).fetchall()
            return [dict(r) for r in rows]

    def action(self, ident, action, chapter=None):
        with self.lock:
            job = self.get(ident)
            with self.db:
                if action == "pause":
                    self.db.execute(
                        "UPDATE jobs SET status='paused' WHERE id=?", (ident,)
                    )
                elif action == "resume":
                    self.db.execute(
                        "UPDATE jobs SET status='queued',error='' WHERE id=?", (ident,)
                    )
                elif action == "priority":
                    if not any(s["chapter"] == chapter for s in job["segments"]):
                        raise ValueError("Unknown chapter")
                    self.db.execute(
                        "UPDATE segments SET priority=CASE WHEN chapter=? THEN 1 ELSE 0 END WHERE job=?",
                        (chapter, ident),
                    )
                else:
                    raise ValueError("Unknown action")
                self.db.execute(
                    "UPDATE jobs SET updated=? WHERE id=?", (time.time(), ident)
                )
            self.wake.set()
            return self.get(ident)

    def clone_voice(self, ident, engine, voice, consent, budget):
        job = self.get(ident)
        chapters = []
        for s in job["segments"]:
            while len(chapters) <= s["chapter"]:
                chapters.append({"title": s["title"], "text": ""})
            chapters[s["chapter"]]["text"] += s["text"]
        return self.create(
            b"", engine, voice, consent, budget, {**job, "chapters": chapters}
        )

    def process_one(self):
        with self.lock:
            row = self.db.execute(
                "SELECT s.*,j.engine,j.voice,j.consent,j.spent,j.budget,j.remote_fingerprint FROM segments s JOIN jobs j ON s.job=j.id WHERE s.status='pending' AND j.status IN ('queued','running') ORDER BY s.priority DESC,j.created,s.idx LIMIT 1"
            ).fetchone()
            if row is None:
                with self.db:
                    self.db.execute(
                        "UPDATE jobs SET status='complete',updated=? WHERE status IN ('queued','running') AND NOT EXISTS(SELECT 1 FROM segments WHERE job=jobs.id AND status!='ready')",
                        (time.time(),),
                    )
                return False
            r = dict(row)
            ident, idx = r["job"], r["idx"]
            try:
                if (
                    r["engine"] == "compatible"
                    and r["remote_fingerprint"] != remote_fingerprint()
                ):
                    raise ValueError(
                        "Remote provider/model changed; create a new consented voice version"
                    )
                self.capacity()
                self.engines.validate(r["engine"], r["voice"], bool(r["consent"]))
                charge = (
                    len(r["text"]) * self.rate() if r["engine"] == "compatible" else 0
                )
                total = self.db.execute("SELECT reserved FROM ledger").fetchone()[0]
                cap = float(os.getenv("TTS_REMOTE_TOTAL_BUDGET", "0"))
                if charge and (
                    not math.isfinite(cap)
                    or cap <= 0
                    or charge + total > cap
                    or r["spent"] + charge > r["budget"]
                ):
                    raise ValueError("Remote budget exhausted")
                with self.db:
                    self.db.execute(
                        "UPDATE segments SET status='running' WHERE job=? AND idx=?",
                        (ident, idx),
                    )
                    self.db.execute(
                        "UPDATE jobs SET status='running',spent=spent+?,updated=? WHERE id=?",
                        (charge, time.time(), ident),
                    )
                    self.db.execute("UPDATE ledger SET reserved=reserved+?", (charge,))
            except Exception as e:
                with self.db:
                    self.db.execute(
                        "UPDATE jobs SET status='error',error=? WHERE id=?",
                        (str(e), ident),
                    )
                return True
        target = self.root / ident / (str(idx) + ".wav")
        temp = target.with_name(str(idx) + ".tmp.wav")
        try:
            started = time.monotonic()
            self.engines.synthesize(r["engine"], r["voice"], r["text"], temp)
            with wave.open(str(temp), "rb") as audio:
                duration = audio.getnframes() / audio.getframerate()
            if not 0 < duration <= 600 or temp.stat().st_size > 20 * 1024 * 1024:
                raise ValueError("Invalid generated audio")
            temp.replace(target)
            with self.lock, self.db:
                self.db.execute(
                    "UPDATE segments SET status='ready',duration=? WHERE job=? AND idx=?",
                    (duration, ident, idx),
                )
                self.db.execute(
                    "UPDATE jobs SET updated=? WHERE id=?", (time.time(), ident)
                )
            print(
                json.dumps(
                    {
                        "event": "segment",
                        "engine": r["engine"],
                        "seconds": round(time.monotonic() - started, 3),
                        "audioSeconds": round(duration, 3),
                    }
                ),
                flush=True,
            )
        except Exception:
            # Never include upstream errors: they can contain credentials or book text.
            with self.lock, self.db:
                self.db.execute(
                    "UPDATE segments SET status='pending' WHERE job=? AND idx=?",
                    (ident, idx),
                )
                self.db.execute(
                    "UPDATE jobs SET status='error',error='Synthesis failed; check engine configuration. Remote reservation retained.',updated=? WHERE id=?",
                    (time.time(), ident),
                )
        finally:
            temp.unlink(missing_ok=True)
        return True

    def run(self):
        cleaned = 0
        last_work = time.monotonic()
        while not self.stop.is_set():
            if time.time() - cleaned > 3600:
                self.cleanup()
                cleaned = time.time()
            if not self.process_one():
                if time.monotonic() - last_work > 60 and self.engines.loaded is not None:
                    self.engines.loaded = None
                    self.engines.key = None
                    gc.collect()
                self.wake.wait(2)
                self.wake.clear()
            else:
                last_work = time.monotonic()

    def cleanup(self):
        days = int(os.getenv("TTS_CACHE_DAYS", "30"))
        if days <= 0:
            return
        with self.lock:
            rows = self.db.execute(
                "SELECT id FROM jobs WHERE status='complete' AND updated<?",
                (time.time() - days * 86400,),
            ).fetchall()
            for row in rows:
                self.delete(row[0])

    def delete(self, ident):
        with self.lock:
            self.get(ident)
            if self.db.execute(
                "SELECT 1 FROM segments WHERE job=? AND status='running'", (ident,)
            ).fetchone():
                raise ValueError("Wait for current segment before deletion")
            with self.db:
                self.db.execute("DELETE FROM segments WHERE job=?", (ident,))
                self.db.execute("DELETE FROM jobs WHERE id=?", (ident,))
            shutil.rmtree(self.root / ident, ignore_errors=True)

    def export(self, ident):
        # Shared lock prevents duplicate exports and cleanup while ffmpeg reads files.
        with self.lock:
            job = self.get(ident)
            if job["ready"] != job["total"]:
                raise ValueError("Finish all segments before M4B export")
            folder = self.root / ident
            output = folder / "book.m4b"
            if output.is_file():
                return output
            self.capacity(sum(p.stat().st_size for p in folder.glob("*.wav")))
            concat = folder / "concat.txt"
            meta = folder / "metadata.txt"
            temp = folder / "export.tmp.m4b"
            concat.write_text(
                "".join("file '" + str(s["idx"]) + ".wav'\n" for s in job["segments"])
            )

            def esc(s):
                return (
                    str(s)
                    .replace("\\", "\\\\")
                    .replace("=", "\\=")
                    .replace(";", "\\;")
                    .replace("#", "\\#")
                    .replace("\n", " ")
                )

            contents = (
                ";FFMETADATA1\ntitle="
                + esc(job["title"])
                + "\nartist="
                + esc(job["author"])
                + "\ncomment=AI-generated narration\n"
            )
            cursor, chapter, chapter_start, title = 0.0, None, 0.0, ""

            def block(start, end, title):
                return f"[CHAPTER]\nTIMEBASE=1/1000\nSTART={round(start * 1000)}\nEND={round(end * 1000)}\ntitle={esc(title)}\n"

            for s in job["segments"]:
                if chapter is not None and chapter != s["chapter"]:
                    contents += block(chapter_start, cursor, title)
                    chapter_start = cursor
                chapter, title = s["chapter"], s["title"]
                cursor += s["duration"]
            contents += block(chapter_start, cursor, title)
            meta.write_text(contents)
            try:
                subprocess.run(
                    [
                        "ffmpeg",
                        "-v",
                        "error",
                        "-nostdin",
                        "-y",
                        "-f",
                        "concat",
                        "-safe",
                        "1",
                        "-i",
                        str(concat),
                        "-i",
                        str(meta),
                        "-map_metadata",
                        "1",
                        "-map_chapters",
                        "1",
                        "-c:a",
                        "aac",
                        "-b:a",
                        "64k",
                        "-movflags",
                        "+faststart",
                        str(temp),
                    ],
                    check=True,
                    timeout=1800,
                    capture_output=True,
                )
                temp.replace(output)
            finally:
                temp.unlink(missing_ok=True)
            return output
