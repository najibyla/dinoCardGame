# Demo recording

`demo.tape` is a [VHS](https://github.com/charmbracelet/vhs) script that
records a two-player game and writes `demo.gif`.

```bash
go install github.com/charmbracelet/vhs@latest
make build
vhs demo/demo.tape
```

It starts the server on port 7790, opens two clients side by side in tmux,
plays a card from each, and shows the server refusing a move made out of
turn. Setup and teardown are wrapped in `Hide`/`Show`, so the recording
contains only the game.

Needs `tmux` and `ttyd` on PATH (VHS pulls in `ttyd` itself on most
systems). The port differs from the default 7777 so a server you already
have running is left alone.

Re-run it after any change to the client: the GIF in the README should
never show an interface that no longer exists.
