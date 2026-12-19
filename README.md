# clipon-ai

A tiny personal chatbox in pure Python (standard library only). Run it on a small pocket board,
plug or clip that board into a laptop or phone, open a web page and chat. It works fully offline,
and can optionally use a local model or an online one.

This is a **demonstration project**. It shows how small and dependency-free a chat gadget can be.
It is not a language model by itself, it is **not proven on wearables or real boards** (only tested on
a laptop), and the [limits](#limitations-read-these) below matter.

## Try it (laptop or any computer with Python 3.10+)

```bash
pip install git+https://github.com/yurtseveronder-design/clipon-ai.git
clipon serve            # then open http://127.0.0.1:8000
clipon chat             # or chat in the terminal
clipon doctor           # shows what is available and the size on disk
```

No installation is needed to try it from a clone: `PYTHONPATH=src python -m clipon serve`.

## The three brains

| Brain | What it is | Needs | On by default |
|---|---|---|---|
| **offline** | Searches your notes (`.md` / `.txt`), does simple arithmetic, tells the time | Nothing | Yes (fallback) |
| **local** | A language model on the same board, reached over HTTP | A local server such as [llama.cpp](https://github.com/ggml-org/llama.cpp)'s `llama-server` or Ollama (not included) | Used automatically if found |
| **online** | A hosted model | An API key and a model name | **No.** Only with `--brain online` |

`--brain auto` (the default) uses the local model if one answers, otherwise the offline brain. If a
local model fails mid-chat, it falls back to the offline brain and says so. The online brain is
never chosen automatically, and if it fails you see the error instead of a silent switch.

```bash
# teach the offline brain: put .md or .txt files in ./notes, blank line between topics
clipon serve

# use a local model already running on this board
clipon serve --brain local --model <name>

# use a hosted model (any OpenAI-compatible endpoint)
export CLIPON_API_KEY=...
clipon serve --brain online --model <name> --online-url https://api.openai.com/v1
```

Every message passes a small keyword guard before it reaches any brain.

## Put it on a gadget

The idea is a small board (a Raspberry Pi Zero 2 W or similar, running normal Linux and Python)
that you plug into another device. Over USB or WiFi it shows up as a network address, and you
chat in the browser.

```bash
clipon serve --host 0.0.0.0 --token choose-a-long-random-string
# then open http://<board-address>:8000/?token=choose-a-long-random-string
```

Clipon **refuses** to listen on a non-local address without a token. It is plain HTTP, so use it
only on a network you trust.

## What was measured

Measured on a laptop-class x86-64 Linux machine with Python 3.13, in a clean virtual environment:

- Source size: about 26 KiB, with no third-party dependencies.
- The running offline server used about 23 MB of memory.
- 30 automated tests pass, including a real HTTP server, a fake model server, and checks that the
  API key is sent to the model but never returned to the chat.

CI runs the tests on Python 3.10 to 3.13.

## Limitations (read these)

- **Not tested on real hardware.** Everything above was run on a laptop. It should run on any
  board with Linux and Python 3.10+, but I have not tried one. The memory and speed on a small
  board are unknown.
- **CPython only.** It uses `http.server`, `urllib` and `ast`. It does **not** run on MicroPython
  or CircuitPython, and it cannot be installed on a watch OS such as watchOS or Wear OS.
- **The offline brain is not an AI model.** It is keyword search over your notes plus a few fixed
  rules. It will not reason or hold a conversation. Its answers are only as good as the notes.
- **A real model needs more than this repo.** The local brain needs a separate model server and a
  board with enough memory. Small quantised models are typically a few hundred MB to about 1 GB,
  but I have not run one with clipon yet, so the speed is unknown.
- **The guard is weak.** It matches a few obvious phrases. Paraphrases, other languages and encoded
  text get through. It is a speed bump, not a security boundary.
- **Privacy.** With `--brain online`, your messages are sent to that provider. Offline and local
  modes keep everything on the device.
- **Memory is short.** Only the last few turns of each chat are kept, in memory, and
  nothing is saved to disk.
- **No TLS or user accounts.** The only access control is the optional shared token.

## Development

```bash
pip install -e ".[dev]"
python -m unittest discover -s tests -t .
ruff check . && ruff format --check .
```

## Licence

MIT, see [LICENSE](LICENSE).
