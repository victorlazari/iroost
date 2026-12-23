# For AI assistants

- Asked to **create, register or set up an iroost profile**: follow [docs/profiles.md](docs/profiles.md)
  exactly. Ask for the name, the target and the repositories folder; never guess them; confirm before running
  `iroost profile add`.
- Profiles (`~/.config/iroost/profiles/*.conf`) hold hosts and key paths: never copy them into this repository,
  commit them, or print key contents.
- Asked to **install or set up iroost**: the person runs `iroost setup` themselves; it asks its own questions and
  installs or changes nothing without a yes. Never answer its questions for them, and never run `install.sh` or
  `iroost setup` against their home folder from a test.
- The code is Go: one program, `cmd/iroost`, whose commands live in the packages of `internal/` (the README's
  "Inside the repository" lists them). Check with `go vet ./... && go test -race ./...`. `install.sh` is bash and
  must run on macOS's bash 3.2 (`/bin/bash -n install.sh`, `bash tests/bootstrap.sh`); `bin/iroost` is a POSIX `sh`
  shim for installs that link into a clone (`sh tests/shim.sh`). There is no zsh and no fzf.
- Scripts sent to a profile's machine run as POSIX `sh` (through `internal/machine`): no bashisms or zsh syntax
  inside them. They live in `scripts/`, embedded in the program; a machine needs only `sh` and `tmux`.
- The version is the release tag, set at build time (`-ldflags "-X main.version=X.Y.Z"`): never a constant in code.
- Everything the panel draws, menus and prompts included, goes through `internal/render` and one Bubble Tea
  program: nothing else writes to its terminal. It reaches files, machines and the other commands only through
  `panel.World` (`internal/legacy`). `python3 tests/panel-go.py` runs it under a real terminal.
- The setup (`internal/setup`) is one state machine with two front ends (full screen, and `--plain` line by line).
  Its rules are not negotiable: one question per screen, Enter is the suggestion, `b` back, `q` quit and save, `?`
  explain, OK or PROBLEM in words as well as colour, no dim grey, at most 72 columns, no timeouts, nothing installed
  or changed without a screen listing it and a yes. Every screen has a golden file; `iroost doctor` runs the same
  checks (`internal/check`) and `iroost doctor --fix` the same fixes.
- The tmux titles `_fit` sets (`iroost|list|id=N`, `iroost|view|KEY|STATE|id=N`, `iroost|wide|KEY|STATE|id=N`) are
  parsed by `internal/gateway/client.js`: change both or neither.
- The notification app is `internal/notify/applet.applescript`, built by `iroost doctor --fix` only. It reads one
  JSON object on stdin and runs only the `argv` a notification carries; session text never becomes script text.
  Changing the script or the icon changes `stamp()`, and the doctor offers the rebuild.
- Tests never touch a person's tmux, home or profiles: a temporary `HOME` first, `TMUX` unset, and a server of their
  own (a `tmux` stand-in first on PATH, or `IROOST_TMUX_SOCKET`). Never the default server, never the socket named
  `iroost`.
- Asked to **fix a problem with the panel**: run `iroost doctor` first, then follow
  [docs/troubleshooting.md](docs/troubleshooting.md). Add any new problem and its fix there.

# Releases

- Every commit merged into `main` is released by `.github/workflows/release.yml` (tag `vX.Y.Z` + GitHub release).
  The bump comes from the squash-merge title: `type!:` major, `feat` minor, anything else patch. Rules and tests:
  `.github/scripts/next-version.sh`, `tests/next-version.sh`.

Current implementation handoff and phase checkpoints: [development plan](docs/plans/2026-12-06-implementation-handoff.md).
