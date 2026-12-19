"""The interchangeable "brains": offline notes search, and any OpenAI-compatible HTTP endpoint.

Only the standard library is used. The offline brain is retrieval over your own notes plus a few
fixed rules. It is not a language model. The HTTP brain talks to a model somewhere else: a local
llama.cpp server on the same board, or a hosted API.
"""

from __future__ import annotations

import ast
import json
import math
import operator
import re
import urllib.error
import urllib.request
from collections import Counter
from datetime import datetime
from pathlib import Path

SYSTEM_PROMPT = (
    "You are Clipon, a small personal assistant running on a pocket device. "
    "Keep answers short and plain. If you do not know, say so."
)

_TOKEN = re.compile(r"[a-z0-9']+")
_STOP = frozenset(
    "a an and are as at be by for from has have how i in is it of on or that the this to was "
    "what when where which who why with you your me my do does can about tell know get".split()
)
_BINOPS = {
    ast.Add: operator.add,
    ast.Sub: operator.sub,
    ast.Mult: operator.mul,
    ast.Div: operator.truediv,
    ast.FloorDiv: operator.floordiv,
    ast.Mod: operator.mod,
    ast.Pow: operator.pow,
}


class BrainError(RuntimeError):
    """A brain could not produce an answer. The message never contains secrets."""


def _tokens(text: str) -> list[str]:
    return [t for t in _TOKEN.findall(text.lower()) if t not in _STOP]


def safe_eval(expression: str) -> float | int:
    """Evaluate plain arithmetic only. Anything else raises ValueError."""
    if len(expression) > 100:
        raise ValueError("expression too long")
    try:
        tree = ast.parse(expression.strip(), mode="eval")
    except SyntaxError as exc:
        raise ValueError("not arithmetic") from exc

    def walk(node: ast.AST) -> float | int:
        if isinstance(node, ast.Expression):
            return walk(node.body)
        if isinstance(node, ast.Constant) and type(node.value) in (int, float):
            return node.value
        if isinstance(node, ast.UnaryOp) and isinstance(node.op, (ast.USub, ast.UAdd)):
            value = walk(node.operand)
            return -value if isinstance(node.op, ast.USub) else value
        if isinstance(node, ast.BinOp) and type(node.op) in _BINOPS:
            left, right = walk(node.left), walk(node.right)
            if isinstance(node.op, ast.Pow) and (abs(right) > 100 or abs(left) > 1e6):
                raise ValueError("power too large")
            try:
                return _BINOPS[type(node.op)](left, right)
            except ZeroDivisionError as exc:
                raise ValueError("division by zero") from exc
        raise ValueError("not arithmetic")

    return walk(tree)


class OfflineBrain:
    """Answers from your notes (TF-IDF search) and a few fixed rules. Needs no model, no network."""

    name = "offline"
    MIN_SCORE = 0.5

    def __init__(self, notes_dir: Path | None = None) -> None:
        self.chunks: list[tuple[str, str, Counter]] = []
        self._idf: dict[str, float] = {}
        if notes_dir is not None and notes_dir.is_dir():
            for path in sorted(notes_dir.rglob("*")):
                if path.suffix.lower() in {".md", ".txt"} and path.is_file():
                    self._add(path.name, path.read_text(encoding="utf-8", errors="replace"))
        self._build_idf()

    def _add(self, source: str, text: str) -> None:
        title = ""
        for block in re.split(r"\n\s*\n", text):
            block = block.strip()
            if block.startswith("#") and "\n" not in block:
                title = block.lstrip("# ").strip()
                continue
            if len(block) >= 20:
                body = f"{title}: {block}" if title else block
                self.chunks.append((source, body, Counter(_tokens(body))))

    def _build_idf(self) -> None:
        n = len(self.chunks)
        df: Counter = Counter()
        for _, _, counts in self.chunks:
            df.update(counts.keys())
        self._idf = {term: math.log((1 + n) / (1 + d)) + 1 for term, d in df.items()}

    def _search(self, query: str) -> tuple[float, str, str]:
        """Score = share of the question's (idf-weighted) words found in the note."""
        q = {t for t in _tokens(query) if t in self._idf}
        if not q:
            return 0.0, "", ""
        total = sum(self._idf[t] for t in q)
        best = (0.0, "", "")
        for source, text, counts in self.chunks:
            score = sum(self._idf[t] for t in q if t in counts) / total
            if score > best[0]:
                best = (score, source, text)
        return best

    def reply(self, history: list[dict[str, str]], message: str) -> str:
        text = message.strip()
        low = text.lower().rstrip("?!. ")
        if re.fullmatch(r"(hi|hello|hey|good (morning|afternoon|evening))( clipon)?", low):
            return "Hello! Ask me something, or type 'help'."
        if low == "help":
            return (
                "I answer from the notes in my notes folder, do simple arithmetic "
                "(try '12 * (3 + 4)'), and tell the time. Add .md or .txt files to teach me more."
            )
        if re.search(r"\bwhat('s| is)? the time\b|\bwhat time is it\b", low):
            return "It is " + datetime.now().strftime("%H:%M") + " on this device."
        if re.search(r"\b(today'?s date|what('s| is) the date|what day is it)\b", low):
            return "Today is " + datetime.now().strftime("%A %d %B %Y") + "."
        expr = re.sub(r"^(what is|what's|calculate|calc)\s+", "", low)
        if re.fullmatch(r"[\d\s+\-*/().%]+", expr) and re.search(r"\d", expr):
            try:
                value = safe_eval(expr)
                return f"{expr} = {value:g}" if isinstance(value, float) else f"{expr} = {value}"
            except ValueError as exc:
                return f"I could not work that out ({exc})."
        score, source, chunk = self._search(text)
        if score >= self.MIN_SCORE:
            return f"{chunk}\n\n(from {source})"
        return (
            "I do not know that. I am the offline brain, so I only know what is in my notes. "
            "Add a note file, or connect a local or online model."
        )


class HTTPBrain:
    """Any OpenAI-compatible chat endpoint (llama.cpp's llama-server, Ollama, or a hosted API)."""

    def __init__(
        self,
        name: str,
        base_url: str,
        model: str = "",
        api_key: str = "",
        timeout: float = 120.0,
    ) -> None:
        self.name = name
        self.base_url = base_url.rstrip("/")
        self.model = model
        self._api_key = api_key
        self.timeout = timeout

    def _headers(self) -> dict[str, str]:
        headers = {"Content-Type": "application/json"}
        if self._api_key:
            headers["Authorization"] = "Bearer " + self._api_key
        return headers

    def available(self, timeout: float = 1.0) -> bool:
        req = urllib.request.Request(self.base_url + "/models", headers=self._headers())
        try:
            with urllib.request.urlopen(req, timeout=timeout) as resp:
                return resp.status == 200
        except (urllib.error.URLError, OSError, ValueError):
            return False

    def reply(self, history: list[dict[str, str]], message: str) -> str:
        payload = {
            "messages": [
                {"role": "system", "content": SYSTEM_PROMPT},
                *history,
                {"role": "user", "content": message},
            ],
            "max_tokens": 512,
            "temperature": 0.3,
        }
        if self.model:
            payload["model"] = self.model
        req = urllib.request.Request(
            self.base_url + "/chat/completions",
            data=json.dumps(payload).encode("utf-8"),
            headers=self._headers(),
            method="POST",
        )
        try:
            with urllib.request.urlopen(req, timeout=self.timeout) as resp:
                data = json.loads(resp.read().decode("utf-8"))
            return str(data["choices"][0]["message"]["content"]).strip()
        except urllib.error.HTTPError as exc:
            raise BrainError(f"{self.name} brain: HTTP {exc.code}") from exc
        except (urllib.error.URLError, OSError) as exc:
            raise BrainError(f"{self.name} brain unreachable") from exc
        except (ValueError, KeyError, IndexError, TypeError) as exc:
            raise BrainError(f"{self.name} brain sent an unexpected reply") from exc
