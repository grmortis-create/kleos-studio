"""SQLModel schema: jobs, their events, and clips.

The columns match the original studio tables so API responses keep their
shape; the foreign keys to studio tables (video, channel) are gone —
``video_id`` / ``channel_id`` / ``source_video_id`` stay as plain columns.
"""
from __future__ import annotations

from datetime import datetime
from typing import Any, Optional

from sqlalchemy import JSON, Column, Text
from sqlmodel import Field, SQLModel


def utcnow() -> datetime:
    return datetime.utcnow()


class JobStatus:
    QUEUED = "queued"
    RUNNING = "running"
    SUCCEEDED = "succeeded"
    FAILED = "failed"
    CANCELLED = "cancelled"


class JobType:
    CLIP = "clip"                # fetch a link and cut AI clips from it
    RENDER = "render"            # render an editor edit of one clip as a new version


class Job(SQLModel, table=True):
    id: Optional[int] = Field(default=None, primary_key=True)
    type: str = JobType.CLIP
    title: str = ""
    channel_id: Optional[int] = None
    video_id: Optional[int] = Field(default=None, index=True)
    status: str = Field(default=JobStatus.QUEUED, index=True)
    progress: float = 0.0                     # 0..1
    current_stage: str = ""
    params: dict[str, Any] = Field(default_factory=dict, sa_column=Column(JSON))
    result: dict[str, Any] = Field(default_factory=dict, sa_column=Column(JSON))
    error: Optional[str] = Field(default=None, sa_column=Column(Text))
    created_at: datetime = Field(default_factory=utcnow)
    started_at: Optional[datetime] = None
    finished_at: Optional[datetime] = None


class JobEvent(SQLModel, table=True):
    id: Optional[int] = Field(default=None, primary_key=True)
    job_id: int = Field(index=True)
    ts: datetime = Field(default_factory=utcnow)
    level: str = "info"                       # debug|info|warn|error|success
    stage: str = ""
    message: str = Field(default="", sa_column=Column(Text))
    data: dict[str, Any] = Field(default_factory=dict, sa_column=Column(JSON))


class Clip(SQLModel, table=True):
    """A short-form clip cut from a source video."""
    id: Optional[int] = Field(default=None, primary_key=True)
    source_video_id: Optional[int] = Field(default=None, index=True)
    source_path: str = ""                      # absolute path to the source .mp4
    origin: str = "url"                        # url|import
    title: str = ""
    caption: str = Field(default="", sa_column=Column(Text))
    hashtags: list[str] = Field(default_factory=list, sa_column=Column(JSON))
    start_sec: float = 0.0
    end_sec: float = 0.0
    aspect: str = "9:16"                       # 9:16|16:9
    status: str = Field(default="draft", index=True)   # draft|rendering|ready|failed
    out_path: Optional[str] = None
    score: float = 0.0                         # 0..100 clip-worthiness
    auto: bool = True
    options: dict[str, Any] = Field(default_factory=dict, sa_column=Column(JSON))
    words: list[dict] = Field(default_factory=list, sa_column=Column(JSON))  # clip-relative timings
    meta: dict[str, Any] = Field(default_factory=dict, sa_column=Column(JSON))
    created_at: datetime = Field(default_factory=utcnow)
    updated_at: datetime = Field(default_factory=utcnow)


def dump(obj) -> dict:
    """A row as JSON-ready dict; timestamps are UTC, marked with a trailing Z."""
    d = obj.model_dump() if hasattr(obj, "model_dump") else dict(obj)
    for k, v in d.items():
        if isinstance(v, datetime):
            d[k] = v.isoformat() + ("Z" if v.tzinfo is None else "")
    return d
