# For AI assistants

- Asked to **create, register or set up an iroost profile**: follow [docs/profiles.md](docs/profiles.md)
  exactly. Ask for the name, the target and the repositories folder; never guess them; confirm before running
  `iroost profile add`.
- Profiles (`~/.config/iroost/profiles/*.conf`) hold hosts and key paths: never copy them into this repository,
  commit them, or print key contents.
- The code is Go (the panel: `cmd/iroost-panel` and `internal/`), zsh (`bin/iroost`, `lib/*.zsh`: the layout, the
  viewer, sessions, profiles, remote) and bash (`install.sh`, which must run on macOS's bash 3.2). Check with
  `zsh -n bin/iroost lib/*.zsh` and `bash -n install.sh`.
- Scripts sent to a profile's machine go through `on` as POSIX `sh`: no bashisms or zsh syntax inside them. They live
  in `scripts/` (one copy: zsh reads the files, Go embeds them).
- The panel is the root Go module (`gateway/` is its own). Everything it draws, menus and prompts included, goes
  through `internal/render` and one Bubble Tea program: nothing else writes to its terminal, and there is no fzf.
  It reaches files, machines and `bin/iroost` verbs only through `panel.World` (`internal/legacy`). Check with
  `go vet ./... && go test -race ./...` and `python3 tests/panel-go.py`.
- Tests never touch a person's tmux: they put a `tmux` stand-in first on PATH that sends every call to a server of
  their own, and unset `TMUX`.
- Asked to **fix a problem with the panel**: run `iroost doctor` first, then follow
  [docs/troubleshooting.md](docs/troubleshooting.md). Add any new problem and its fix there.

# Releases

- Every commit merged into `main` is released by `.github/workflows/release.yml` (tag `vX.Y.Z` + GitHub release).
  The bump comes from the squash-merge title: `type!:` major, `feat` minor, anything else patch. Rules and tests:
  `.github/scripts/next-version.sh`, `tests/next-version.sh`.
