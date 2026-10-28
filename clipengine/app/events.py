"""Job event log.

Every meaningful step a job takes is ``emit()``-ed and stored as a JobEvent
row, so ``GET /api/jobs/{id}`` can show the history. (The studio also pushed
events over a WebSocket; Kleos polls, so ``publish`` is a no-op hook.)
"""
from __future__ import annotations

import logging
from datetime import datetime

from .db import session_scope
from .models import JobEvent

log = logging.getLogger("events")


class EventBus:
    def publish(self, event: dict) -> None:
        """Live fan-out hook (nothing subscribes in the engine)."""

    def emit(self, job_id: int | None, *, type: str = "log", level: str = "info", stage: str = "",
             message: str = "", data: dict | None = None, persist: bool = True) -> None:
        data = data or {}
        if persist and job_id is not None and type == "log":
            try:
                with session_scope() as s:
                    s.add(JobEvent(job_id=job_id, ts=datetime.utcnow(), level=level,
                                   stage=stage, message=message, data=data))
            except Exception:  # noqa: BLE001
                pass
        if message:
            log.log(logging.WARNING if level in ("warn", "error") else logging.INFO,
                    "job %s [%s] %s", job_id, stage, message)


bus = EventBus()
