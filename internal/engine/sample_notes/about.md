# About clipon

Clipon is a tiny personal chatbox with no dependencies, written in Go. It is meant to run on a
small pocket board that you clip onto or plug into another device, then talk to through a web page.

Clipon has three brains. The offline brain answers from the notes in this folder and works with no
network. The local brain talks to a small language model running on the same board. The online
brain talks to a hosted model, and only when you switch it on yourself.

To teach the offline brain something new, put a .md or .txt file in a folder called notes next to
where you start clipon. Separate topics with a blank line.

Clipon checks every message with a small keyword guard before it reaches any brain. The guard is
simple and easy to get around, so do not rely on it for real security.
