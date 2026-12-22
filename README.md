# clipon-ai

A tiny personal chatbox in a single file with no dependencies, written in Go. Run it on a small
pocket board, plug or clip that board into a laptop or phone, open a web page and chat. It works
fully offline, and can optionally use a local model or an online one.

This is a **demonstration project**. It shows how small and dependency-free a chat gadget can be.
It is not a language model by itself, it is **not proven on wearables or real boards** (it has
only been run on a laptop), and the [limits](#limitations-read-these) below matter.

## Download and run

Get the file for your device from the [Releases page](../../releases), make it executable and run it.
No installation and no other software is needed.

| Your device | File |
|---|---|
| Raspberry Pi Zero / Zero W / Pi 1 (`uname -m` shows `armv6l`) | `clipon-linux-armv6` |
| Raspberry Pi 2, and Pi Zero 2 W or Pi 3 on a 32-bit OS (`armv7l`) | `clipon-linux-armv7` |
| Raspberry Pi 3/4/5 or other boards on a 64-bit OS (`aarch64`) | `clipon-linux-arm64` |
| PC or server (`x86_64`) | `clipon-linux-amd64` |
| Apple silicon Mac | `clipon-macos-arm64` |
| Windows PC | `clipon-windows-amd64.exe` |

```bash
chmod +x clipon-linux-arm64
./clipon-linux-arm64 serve          # then open http://127.0.0.1:8000
./clipon-linux-arm64 chat           # or chat in the terminal
./clipon-linux-arm64 doctor         # shows what is available and the size on disk
```

Check your download against `SHA256SUMS` from the same release. The files are **unsigned**, so macOS
and Windows may warn before running them.

Or build it yourself with Go 1.22 or newer: `go build -o clipon ./cmd/clipon`
(`scripts/build.sh` builds every platform into `dist/`).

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
./clipon serve

# use a local model already running on this board
./clipon serve --brain local --model <name>

# use a hosted model (any OpenAI-compatible endpoint)
export CLIPON_API_KEY=...
./clipon serve --brain online --model <name> --online-url https://api.openai.com/v1
```

Every message passes a small keyword guard before it reaches any brain.

## Put it on a gadget

The idea is a small board (a Raspberry Pi Zero 2 W or similar, running normal Linux) that you plug
into another device. Over USB or WiFi it shows up as a network address, and you chat in the browser.

```bash
./clipon serve --host 0.0.0.0 --token choose-a-long-random-string
# then open http://<board-address>:8000/?token=choose-a-long-random-string
```

Clipon **refuses** to listen on a non-local address without a token. It is plain HTTP, so use it
only on a network you trust.

## What was measured

On a laptop-class x86-64 Linux machine, using the downloaded release file (built with Go 1.27):

- Program size: 7.2 MiB for the Linux PC build (6.7 to 7.4 MiB for the other platforms). One file.
- Memory: about 9 MB after serving 200 requests with the offline brain.
- 37 automated tests pass, including with Go's race detector, with a real HTTP server and a fake
  model server. As a check that the tests can fail, I deliberately broke four things (the token
  check, the guard, sending the API key, the history limit) and each break was caught.
- CI builds all six platforms and runs the tests on Go 1.22 and the latest Go.

The ARM, Mac and Windows files are **cross-compiled and have not been run**. Only the x86-64 Linux
build has actually been run.

## Limitations (read these)

- **Not proven on wearables or real boards.** Everything above was run on a laptop. It should run
  on any board with the matching file, but I have not tried one. Memory use and speed on a small
  board are unknown.
- **It cannot run on a watch operating system.** Apple Watch (watchOS) and Wear OS only run apps
  built for them, in Swift or Kotlin. This program is for small Linux boards, PCs and Macs.
  Microcontrollers without Linux (for example a bare ESP32) are not supported either.
- **The offline brain is not an AI model.** It is keyword search over your notes plus a few fixed
  rules. It will not reason or hold a conversation. Its answers are only as good as the notes.
  Its list of ignored common words is English only, though notes in other alphabets work.
- **A real model needs more than this program.** The local brain needs a separate model server and
  a board with enough memory. Small quantised models are typically a few hundred MB to about 1 GB,
  but I have not run one with clipon yet, so the speed is unknown.
- **The guard is weak.** It matches a few obvious phrases. Paraphrases, other languages and
  look-alike letters get through. It is a speed bump, not a security boundary.
- **Privacy.** With `--brain online`, your messages are sent to that provider. Offline and local
  modes keep everything on the device.
- **Memory is short.** Only the last few turns of each chat are kept, in memory, and nothing is
  saved to disk.
- **No TLS or user accounts.** The only access control is the optional shared token.

## Python reference version

The first version was written in Python and is kept in [`python/`](python/) as a readable
reference (standard library only, about 26 KiB). It needs Python installed and used more memory
(about 23 MB), so the Go program is the main one.

## Development

```bash
go vet ./... && go test -race ./...
./scripts/build.sh dev
```

## Licence

MIT, see [LICENSE](LICENSE).
