"""A small HTTP server for the chat page and a JSON API. Standard library only."""

from __future__ import annotations

import hmac
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from clipon.engine import Engine
from clipon.ui import PAGE

MAX_BODY = 16 * 1024


class Server(ThreadingHTTPServer):
    daemon_threads = True

    def __init__(self, address: tuple[str, int], engine: Engine, token: str = "", verbose=False):
        super().__init__(address, Handler)
        self.engine = engine
        self.token = token
        self.verbose = verbose


class Handler(BaseHTTPRequestHandler):
    server: Server
    server_version = "clipon"

    def log_message(self, fmt: str, *args) -> None:
        if self.server.verbose:
            super().log_message(fmt, *args)

    def _send(self, code: int, body: bytes, ctype: str) -> None:
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store")
        self.send_header("X-Content-Type-Options", "nosniff")
        self.end_headers()
        self.wfile.write(body)

    def _json(self, code: int, obj: object) -> None:
        self._send(code, json.dumps(obj).encode("utf-8"), "application/json")

    def _authorised(self) -> bool:
        token = self.server.token
        if not token:
            return True
        return hmac.compare_digest(self.headers.get("X-Clipon-Token", ""), token)

    def do_GET(self) -> None:
        if self.path.split("?")[0] == "/":
            self._send(200, PAGE.encode("utf-8"), "text/html; charset=utf-8")
        elif self.path == "/api/status":
            if not self._authorised():
                self._json(401, {"error": "token required"})
            else:
                self._json(200, self.server.engine.status())
        else:
            self._json(404, {"error": "not found"})

    def do_POST(self) -> None:
        if self.path != "/api/chat":
            self._json(404, {"error": "not found"})
            return
        if not self._authorised():
            self._json(401, {"error": "token required"})
            return
        try:
            length = int(self.headers.get("Content-Length", "0"))
        except ValueError:
            length = -1
        if not 0 < length <= MAX_BODY:
            self._json(400, {"error": "body missing or too large"})
            return
        try:
            data = json.loads(self.rfile.read(length).decode("utf-8"))
            message, session = data["message"], str(data.get("session", "default"))[:64]
            if not isinstance(message, str) or not message.strip():
                raise ValueError
        except (ValueError, KeyError, TypeError):
            self._json(400, {"error": 'send JSON like {"message": "hi"}'})
            return
        reply = self.server.engine.ask(session, message.strip())
        self._json(
            200,
            {
                "reply": reply.text,
                "brain": reply.brain,
                "blocked": reply.blocked,
                "note": reply.note,
            },
        )
