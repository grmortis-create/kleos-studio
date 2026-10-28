"""Database engine + session helpers (SQLite via SQLModel)."""
from __future__ import annotations

from contextlib import contextmanager
from typing import Iterator

from sqlalchemy import event
from sqlmodel import Session, SQLModel, create_engine

from .config import DB_PATH

# create_engine does not touch the file; the first connection (init_db) does.
_engine = create_engine(
    f"sqlite:///{DB_PATH.as_posix()}",
    echo=False,
    connect_args={"check_same_thread": False},
)


@event.listens_for(_engine, "connect")
def _set_sqlite_pragma(dbapi_connection, _):
    cur = dbapi_connection.cursor()
    cur.execute("PRAGMA journal_mode=WAL")      # concurrent reads while a job writes
    cur.execute("PRAGMA busy_timeout=5000")
    cur.close()


def init_db() -> None:
    # import models so SQLModel registers every table before create_all
    from . import models  # noqa: F401
    SQLModel.metadata.create_all(_engine)


def get_engine():
    return _engine


@contextmanager
def session_scope() -> Iterator[Session]:
    """Short-lived transactional session — commit on success, rollback on error."""
    s = Session(_engine)
    try:
        yield s
        s.commit()
    except Exception:
        s.rollback()
        raise
    finally:
        s.close()
