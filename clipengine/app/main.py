"""Kleos Clip Engine — HTTP entrypoint.

Run (cwd = the folder that contains ``app/``):

    python -m app.main --host 127.0.0.1 --port 7690

``KCE_DATA_DIR`` must be set: the database, downloads, transcripts, engine
scratch, clips and logs all go below it (and nowhere else).
"""
from __future__ import annotations

import argparse
import asyncio
import contextlib
import logging
import sys

from fastapi import FastAPI

from .config import DATA_DIR, DATA_DIR_SET, ensure_dirs, settings, version
from .db import init_db, session_scope
from .jobs import manager
from .routers import api as api_router
from .routers import clips as clips_router

log = logging.getLogger("kce")


def _clear_stuck_jobs() -> None:
    """A job still marked queued/running is a leftover from a process that died
    mid-run. Nothing will ever finish it, so retire it on boot."""
    from datetime import datetime

    from sqlmodel import select

    from .models import Job, JobStatus
    with session_scope() as s:
        stale = s.exec(select(Job).where(Job.status.in_([JobStatus.RUNNING, JobStatus.QUEUED]))).all()
        for j in stale:
            j.status = JobStatus.FAILED
            j.error = "interrupted — the clip engine restarted while this job was running"
            j.finished_at = j.finished_at or datetime.utcnow()
            s.add(j)
    if stale:
        log.info("retired %d interrupted job(s) from the previous run", len(stale))


@contextlib.asynccontextmanager
async def lifespan(_app: FastAPI):
    ensure_dirs()
    init_db()
    from .providers import llm  # noqa: F401  (registers the LLM providers)
    _clear_stuck_jobs()
    manager.start(asyncio.get_running_loop())
    log.info("Kleos Clip Engine %s ready (data: %s)", version(), DATA_DIR)
    yield


app = FastAPI(title=settings.get("app_name"), version=version(), lifespan=lifespan,
              docs_url=None, redoc_url=None, openapi_url=None)
app.include_router(api_router.router)
app.include_router(clips_router.router)


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(prog="python -m app.main", description="Kleos Clip Engine HTTP server")
    ap.add_argument("--host", default="127.0.0.1", help="address to bind (default 127.0.0.1)")
    ap.add_argument("--port", type=int, default=7690, help="port to listen on (default 7690)")
    ap.add_argument("--log-level", default="info", choices=["critical", "error", "warning", "info", "debug"])
    args = ap.parse_args(argv)
    if not DATA_DIR_SET:
        print("kleos-clip-engine: set KCE_DATA_DIR to the folder the engine may write to", file=sys.stderr)
        return 2
    logging.basicConfig(level=getattr(logging, args.log_level.upper()), stream=sys.stderr,
                        format="%(asctime)s %(levelname)s %(name)s: %(message)s")
    import uvicorn
    uvicorn.run(app, host=args.host, port=args.port, log_level=args.log_level,
                access_log=False, reload=False, workers=1)
    return 0


if __name__ == "__main__":
    sys.exit(main())
