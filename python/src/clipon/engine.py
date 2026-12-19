"""Chat engine: picks a brain, guards the input, keeps short per-session history."""

from __future__ import annotations

import os
import time
from collections import OrderedDict, deque
from dataclasses import dataclass
from pathlib import Path

from clipon import guard
from clipon.brains import BrainError, HTTPBrain, OfflineBrain

SAMPLE_NOTES = Path(__file__).parent / "sample_notes"
MAX_SESSIONS = 100
HISTORY_TURNS = 6
BLOCKED_TEXT = "I can't help with that request, so I did not process it."


class SetupError(ValueError):
    """The chosen brain is not configured. The message says what is missing."""


@dataclass(frozen=True)
class Reply:
    text: str
    brain: str
    blocked: bool = False
    note: str = ""


class Engine:
    def __init__(
        self,
        mode: str = "auto",
        notes_dir: Path | None = None,
        local_url: str | None = None,
        online_url: str | None = None,
        model: str | None = None,
        api_key: str | None = None,
    ) -> None:
        if mode not in {"auto", "offline", "local", "online"}:
            raise SetupError("brain must be one of: auto, offline, local, online")
        self.mode = mode
        notes = notes_dir if notes_dir is not None else _default_notes()
        self.offline = OfflineBrain(notes)
        model = model if model is not None else os.environ.get("CLIPON_MODEL", "")
        self.local = HTTPBrain(
            "local",
            local_url or os.environ.get("CLIPON_LOCAL_URL", "http://127.0.0.1:8080/v1"),
            model,
        )
        self.online: HTTPBrain | None = None
        if mode == "online":
            key = api_key if api_key is not None else os.environ.get("CLIPON_API_KEY", "")
            if not key:
                raise SetupError("online brain needs the CLIPON_API_KEY environment variable")
            if not model:
                raise SetupError("online brain needs a model name (--model or CLIPON_MODEL)")
            url = online_url or os.environ.get("CLIPON_ONLINE_URL", "https://api.openai.com/v1")
            self.online = HTTPBrain("online", url, model, key)
        self._sessions: OrderedDict[str, deque] = OrderedDict()
        self._local_checked: float | None = None
        self._local_up = False

    def _local_available(self) -> bool:
        now = time.monotonic()
        if self._local_checked is None or now - self._local_checked > 30:
            self._local_up = self.local.available()
            self._local_checked = now
        return self._local_up

    def _history(self, session: str) -> deque:
        if session in self._sessions:
            self._sessions.move_to_end(session)
        else:
            self._sessions[session] = deque(maxlen=HISTORY_TURNS * 2)
            while len(self._sessions) > MAX_SESSIONS:
                self._sessions.popitem(last=False)
        return self._sessions[session]

    def status(self) -> dict[str, object]:
        return {
            "mode": self.mode,
            "offline_notes": len(self.offline.chunks),
            "local_available": self._local_available() if self.mode in {"auto", "local"} else None,
            "online_configured": self.online is not None,
        }

    def ask(self, session: str, message: str) -> Reply:
        verdict = guard.check(message)
        if verdict.blocked:
            return Reply(BLOCKED_TEXT, "guard", True, ", ".join(verdict.reasons))
        history = self._history(session)
        past = list(history)
        brain, note = self._choose()
        try:
            text = brain.reply(past, message)
        except BrainError as exc:
            if self.mode == "online":
                return Reply(f"Error: {exc}", brain.name, False)
            brain, note = self.offline, f"{exc}; used the offline brain instead"
            text = brain.reply(past, message)
        history.append({"role": "user", "content": message})
        history.append({"role": "assistant", "content": text})
        return Reply(text, brain.name, False, note)

    def _choose(self) -> tuple[OfflineBrain | HTTPBrain, str]:
        if self.mode == "offline":
            return self.offline, ""
        if self.mode == "online" and self.online is not None:
            return self.online, ""
        if self.mode == "local":
            return self.local, ""
        if self._local_available():
            return self.local, ""
        return self.offline, "no local model found; used the offline brain"


def _default_notes() -> Path:
    local = Path("notes")
    return local if local.is_dir() else SAMPLE_NOTES
