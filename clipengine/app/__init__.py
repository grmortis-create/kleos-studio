"""Kleos Clip Engine (package ``app``)."""
import os as _os
import sys as _sys

# Keep bytecode out of the source tree: <KCE_DATA_DIR>/cache/pycache, unless
# the caller chose a prefix (PYTHONPYCACHEPREFIX) already.
if _sys.pycache_prefix is None and (_os.environ.get("KCE_DATA_DIR") or "").strip():
    _sys.pycache_prefix = _os.path.join(_os.path.abspath(_os.path.expanduser(_os.environ["KCE_DATA_DIR"].strip())),
                                        "cache", "pycache")
