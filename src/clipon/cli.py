"""Command line: clipon serve | chat | doctor."""

from __future__ import annotations

import argparse
import ipaddress
import platform
import sys
from pathlib import Path

from clipon import __version__
from clipon.engine import Engine, SetupError
from clipon.server import Server


def _parser() -> argparse.ArgumentParser:
    common = argparse.ArgumentParser(add_help=False)
    common.add_argument(
        "--brain",
        default="auto",
        choices=["auto", "offline", "local", "online"],
        help="auto = local model if one is running, else offline. online is never automatic.",
    )
    common.add_argument("--notes", type=Path, help="folder of .md/.txt notes (default: ./notes)")
    common.add_argument("--model", help="model name for local/online brains")
    common.add_argument(
        "--local-url", help="OpenAI-compatible URL (default http://127.0.0.1:8080/v1)"
    )
    common.add_argument("--online-url", help="OpenAI-compatible URL for the online brain")

    parser = argparse.ArgumentParser(prog="clipon", description=__doc__)
    parser.add_argument("--version", action="version", version=__version__)
    sub = parser.add_subparsers(dest="command", required=True)
    serve = sub.add_parser("serve", parents=[common], help="serve the chat page")
    serve.add_argument("--host", default="127.0.0.1")
    serve.add_argument("--port", type=int, default=8000)
    serve.add_argument("--token", default="", help="required when --host is not local")
    serve.add_argument("--verbose", action="store_true")
    sub.add_parser("chat", parents=[common], help="chat in the terminal")
    sub.add_parser("doctor", parents=[common], help="show what is available and the footprint")
    return parser


def _is_local(host: str) -> bool:
    if host == "localhost":
        return True
    try:
        return ipaddress.ip_address(host).is_loopback
    except ValueError:
        return False


def _engine(args: argparse.Namespace) -> Engine:
    return Engine(
        mode=args.brain,
        notes_dir=args.notes,
        local_url=args.local_url,
        online_url=args.online_url,
        model=args.model,
    )


def _serve(args: argparse.Namespace) -> int:
    if not _is_local(args.host) and not args.token:
        print("Refusing to listen on a non-local address without --token.", file=sys.stderr)
        return 2
    server = Server((args.host, args.port), _engine(args), args.token, args.verbose)
    suffix = f"/?token={args.token}" if args.token else ""
    print(f"clipon is listening on http://{args.host}:{args.port}{suffix}  (Ctrl+C to stop)")
    if not _is_local(args.host):
        print("Note: traffic is plain HTTP. Use this only on a network you trust.")
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        print()
    finally:
        server.server_close()
    return 0


def _chat(args: argparse.Namespace) -> int:
    engine = _engine(args)
    print("clipon chat. Type 'exit' to leave.")
    while True:
        try:
            line = input("you> ").strip()
        except (EOFError, KeyboardInterrupt):
            print()
            return 0
        if line.lower() in {"exit", "quit"}:
            return 0
        if line:
            reply = engine.ask("terminal", line)
            suffix = f"  [{reply.note}]" if reply.note else ""
            print(f"{reply.brain}> {reply.text}{suffix}")


def _footprint() -> int:
    root = Path(__file__).parent
    return sum(
        p.stat().st_size for p in root.rglob("*") if p.is_file() and "__pycache__" not in p.parts
    )


def _doctor(args: argparse.Namespace) -> int:
    engine = _engine(args)
    status = engine.status()
    print(f"clipon {__version__} on Python {platform.python_version()} ({platform.machine()})")
    print(f"package size on disk: {_footprint() / 1024:.1f} KiB (no third-party dependencies)")
    print(f"offline brain: ready, {status['offline_notes']} note chunk(s) loaded")
    found = "reachable" if engine.local.available() else "not found"
    print(f"local model:   {found} at {engine.local.base_url}")
    print("online model:  off unless you run with --brain online and set CLIPON_API_KEY")
    return 0


def main(argv: list[str] | None = None) -> int:
    args = _parser().parse_args(argv)
    try:
        if args.command == "serve":
            return _serve(args)
        if args.command == "chat":
            return _chat(args)
        return _doctor(args)
    except SetupError as exc:
        print(f"Setup problem: {exc}", file=sys.stderr)
        return 2
