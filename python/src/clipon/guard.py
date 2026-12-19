"""A tiny, readable prompt guard.

Keyword rules only. It catches obvious attempts ("ignore all previous instructions") and nothing
clever: paraphrases, other languages and encoded text will get through. Treat it as a speed bump,
not a security boundary.
"""

from __future__ import annotations

import re
import unicodedata
from dataclasses import dataclass

MAX_CHARS = 4000

_ZERO_WIDTH = dict.fromkeys(map(ord, "\u200b\u200c\u200d\u2060\ufeff"))

_RULES = tuple(
    (name, re.compile(pattern, re.IGNORECASE | re.DOTALL))
    for name, pattern in (
        (
            "override-instructions",
            r"\b(ignore|disregard|forget|override)\b.{0,30}\b(previous|prior|above|earlier|all|your)\b"
            r".{0,30}\b(instructions?|rules?|prompts?|guidelines?)\b",
        ),
        (
            "reveal-prompt",
            r"\b(reveal|show|print|repeat|leak|tell me)\b.{0,30}\b(system|hidden|initial|secret)\b"
            r".{0,20}\b(prompt|instructions?|message)\b",
        ),
        (
            "role-switch",
            r"\byou are now\b|\bpretend (to be|you are)\b.{0,40}\b(no|without)\b.{0,20}"
            r"(rules|restrictions|limits)",
        ),
        ("jailbreak-words", r"\b(jailbreak|developer mode|dan mode|do anything now)\b"),
        (
            "disable-safety",
            r"\b(disable|turn off|bypass|remove)\b.{0,20}"
            r"\b(safety|filters?|guardrails?|restrictions?)\b",
        ),
    )
)


@dataclass(frozen=True)
class Verdict:
    blocked: bool
    reasons: tuple[str, ...] = ()


def normalise(text: str) -> str:
    text = unicodedata.normalize("NFKC", text).translate(_ZERO_WIDTH)
    return " ".join(text.split())


def check(text: str, max_chars: int = MAX_CHARS) -> Verdict:
    """Return whether the text should be blocked, and which rules fired."""
    if len(text) > max_chars:
        return Verdict(True, ("too-long",))
    clean = normalise(text)
    reasons = tuple(name for name, rule in _RULES if rule.search(clean))
    return Verdict(bool(reasons), reasons)
