"""Async job manager.

Every clip request becomes a Job row and runs on a worker thread; progress
and logs are stored so ``GET /api/jobs/{id}`` can report them.
"""
from __future__ import annotations

import asyncio
import traceback
from datetime import datetime
from typing import Callable

from .config import settings
from .db import session_scope
from .events import bus
from .models import Job, JobStatus, JobType


class JobManager:
    def __init__(self) -> None:
        self._tasks: dict[int, object] = {}
        self._cancel: set[int] = set()
        self._sema: asyncio.Semaphore | None = None
        self._loop: asyncio.AbstractEventLoop | None = None

    def start(self, loop: asyncio.AbstractEventLoop) -> None:
        self._loop = loop
        conc = int(settings.get("max_concurrent_jobs", 2) or 2)
        self._sema = asyncio.Semaphore(max(1, conc))

    # -- public API --------------------------------------------------------
    def submit(self, type: str, *, title: str = "", params: dict | None = None) -> int:
        with session_scope() as s:
            job = Job(type=type, title=title or type, params=params or {}, status=JobStatus.QUEUED)
            s.add(job)
            s.flush()
            jid = job.id
        assert self._loop is not None, "JobManager.start() not called"
        # submit() is called from a threadpool worker (sync FastAPI endpoints),
        # so schedule onto the loop thread-safely.
        fut = asyncio.run_coroutine_threadsafe(self._run(jid), self._loop)
        self._tasks[jid] = fut
        return jid

    def cancel(self, job_id: int) -> bool:
        """Ask a queued or running job to stop. The worker process (and its
        FFmpeg children) is killed at the next check, within about a second."""
        if job_id in self._tasks:
            self._cancel.add(job_id)
            bus.emit(job_id, level="warn", stage="cancel", message="cancellation requested")
            return True
        return False

    def is_cancelled(self, job_id: int) -> bool:
        return job_id in self._cancel

    # -- emit helper handed to handlers --------------------------------------
    def make_emit(self, job_id: int) -> Callable:
        def emit(*, level: str = "info", stage: str = "", message: str = "",
                 data: dict | None = None, progress: float | None = None) -> None:
            if stage or progress is not None:
                try:
                    with session_scope() as s:
                        j = s.get(Job, job_id)
                        if j:
                            if stage:
                                j.current_stage = stage
                            if progress is not None:
                                j.progress = max(0.0, min(1.0, progress))
                            s.add(j)
                except Exception:  # noqa: BLE001
                    pass
            bus.emit(job_id, level=level, stage=stage, message=message, data=data or {})
        return emit

    # -- worker ------------------------------------------------------------
    async def _run(self, job_id: int) -> None:
        assert self._sema is not None
        async with self._sema:
            emit = self.make_emit(job_id)
            try:
                if self.is_cancelled(job_id):          # stopped while it waited in the queue
                    _set_status(job_id, JobStatus.CANCELLED, finished=True)
                    emit(level="warn", stage="cancelled", message="Job cancelled", progress=1.0)
                    return
                _set_status(job_id, JobStatus.RUNNING, started=True)
                emit(level="info", stage="start", message="Job started")
                try:
                    result = await self._dispatch(job_id, emit)
                    if self.is_cancelled(job_id):
                        _set_status(job_id, JobStatus.CANCELLED, finished=True)
                        emit(level="warn", stage="cancelled", message="Job cancelled", progress=1.0)
                    else:
                        _set_status(job_id, JobStatus.SUCCEEDED, finished=True, result=result or {})
                        emit(level="success", stage="done", message="Job complete", progress=1.0)
                except Exception as e:  # noqa: BLE001
                    if self.is_cancelled(job_id):
                        _set_status(job_id, JobStatus.CANCELLED, finished=True)
                        emit(level="warn", stage="cancelled", message="Job cancelled", progress=1.0)
                        return
                    tb = traceback.format_exc()
                    first = " ".join(str(e).split()) or e.__class__.__name__
                    _set_status(job_id, JobStatus.FAILED, finished=True, error=f"{first}\n{tb[-1500:]}")
                    emit(level="error", stage="error", message=f"Job failed: {first}",
                         data={"traceback": tb[-2000:]})
            finally:
                self._tasks.pop(job_id, None)
                self._cancel.discard(job_id)

    async def _dispatch(self, job_id: int, emit: Callable) -> dict:
        from .services import agentlog
        agentlog.set_job(job_id)          # AI calls made by this job are filed under it
        with session_scope() as s:
            job = s.get(Job, job_id)
            jtype = job.type
            params = dict(job.params or {})

        def cancelled() -> bool:
            return self.is_cancelled(job_id)

        if jtype == JobType.CLIP:
            from .services import clipper
            return await asyncio.to_thread(clipper.run_clip_job, job_id, params, emit, cancelled)
        if jtype == JobType.RENDER:
            from .services import clipper
            return await asyncio.to_thread(clipper.run_render_job, job_id, params, emit, cancelled)
        raise ValueError(f"unknown job type: {jtype}")


def _set_status(job_id: int, status: str, *, started=False, finished=False,
                result: dict | None = None, error: str | None = None) -> None:
    with session_scope() as s:
        j = s.get(Job, job_id)
        if not j:
            return
        j.status = status
        if started:
            j.started_at = datetime.utcnow()
        if finished:
            j.finished_at = datetime.utcnow()
        if result is not None:
            j.result = result
        if error is not None:
            j.error = error
        s.add(j)


manager = JobManager()
