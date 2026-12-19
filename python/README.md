# clipon (Python reference version)

This is the original Python version of clipon, kept as a readable reference. The main version is
the Go program in the repository root: see [the main README](../README.md).

It uses only the Python standard library (about 26 KiB of source) and needs Python 3.10+:

```bash
pip install "git+https://github.com/yurtseveronder-design/clipon-ai.git#subdirectory=python"
clipon serve
```

Differences from the Go version:

- The Python guard folds look-alike Unicode letters (NFKC). The Go guard only folds full-width
  letters, because Go's standard library has no NFKC.
- The Python offline search only understands ASCII letters in your notes. The Go version works
  with any alphabet.
- It needs Python installed, and used about 23 MB of memory when running (Go: about 8 MB).
- It does not run on MicroPython or CircuitPython.
