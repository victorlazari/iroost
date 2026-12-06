# Creating an iroost profile

This is the guide an AI assistant (Claude Code, Codex, ChatGPT, Gemini or any other) follows when someone asks to
**create a new iroost profile**. People can follow it too, or run `iroost setup` (the first profile, and other
computers, one question per screen) or `iroost profile add` and answer its questions.

A profile is one machine whose sessions the panel lists: this computer, or another one reached over SSH. The
sessions are Claude Code, agy, opencode or plain terminals, each in tmux.

## What a profile holds

Each profile is a small file, `~/.config/iroost/profiles/<name>.conf`, readable only by its owner:

```
type=local                      # local: this computer · ssh: another machine
host=ubuntu@203.0.113.10        # ssh only: user@host (an alias from ~/.ssh/config works too)
key=~/.ssh/my-server.key        # ssh only, optional: the private key file
port=22                         # ssh only, optional
repos=~/Github/my-repositories  # the folder holding your repositories
root=~/Github/my-repositories   # where other sessions open: always the same as repos
only=~/Github/my-repositories   # list only the sessions inside it: always the same as repos
claude=/Users/me/.local/bin/claude   # found automatically when the profile is created
```

A profile opens and lists only the sessions inside its repositories folder. A session named after a folder in
`repos` opens inside it (`lerian-clients` opens in `repos/lerian-clients`); any other name opens in `repos` itself.
Paths may start with `~`, which is read on the profile's own machine. (Profiles made by older versions may have a
different `root=` or no `only=`; they keep working as written.)

**Profiles never go into git.** They hold hosts, usernames and key paths. They live outside the repository, and the
repository's `.gitignore` refuses `*.conf` files anyway.

## The conversation to have

Ask these questions one at a time, and wait for each answer. Never guess an answer the person has not given.

1. **Name.** "What should this profile be called?" Lowercase letters, digits and dashes, such as
   `macbook-pro-lazari` or `oracle-server`; a `_` becomes a dash (`my_mac` is saved as `my-mac`). If a profile with
   that name exists (`iroost profile list`), say so and ask for another name or whether to replace it.
2. **Target.** "Is it this computer, or another machine over SSH?"
   - This computer: `--local`.
   - SSH: ask for `user@host`, then the key file (optional; empty means their SSH defaults), then the port
     (optional). Never ask for or handle a password or a key's contents: only the path to a key file.
3. **Repositories folder.** "Which folder holds the repositories you work on there?" Always ask: there is no safe
   default. Give an example shaped like their machine, such as `/Users/<them>/Github/my-repositories` for a local
   Mac or `~/my-repositories` for a server, and use exactly what they answer. The profile opens and lists only the
   sessions inside this folder.

Then show a one-line summary and ask them to confirm before creating anything.

## The commands

This computer:

```sh
iroost profile add macbook-pro-lazari --local --repos /Users/lazari/Github/my-repositories
```

Another machine:

```sh
iroost profile add oracle-server --ssh ubuntu@203.0.113.10 --key ~/.ssh/my-server.key \
  --repos '~/my-repositories'
```

Two profiles on one machine need nothing more: each lists only the sessions inside its own folder, so every session
is listed once, and a session in neither folder appears in neither profile.

```sh
iroost profile add personal --local --repos ~/Github/lazari
iroost profile add lerian --local --repos ~/Github/lerian
```

Quote remote paths that start with `~` (`'~/lerian'`), so the local shell does not expand them to the local home.

`profile add` finds Claude Code on that machine and tests the profile **before** it saves it: one line each for
reaching the machine, tmux, Claude Code, the repositories folder and the folder other sessions open in. When the
test fails, nothing is saved, so the same command can simply be run again once the cause is fixed (`--force` saves
it anyway). Read that output back to the person:

- **cannot reach it**: check the host, the key and that the key is accepted (`ssh -i KEY user@host true`).
- **this computer has not met that machine yet**: the first connection to a machine asks whether its key is the
  right one, and iroost never answers that for the person. They run `ssh user@host` once and answer `yes` (or
  `iroost setup`, which shows the fingerprint and asks), then the same `profile add` again.
- **tmux: missing**: install tmux on that machine (`sudo apt-get install -y tmux`, `brew install tmux`).
- **claude: missing**: install Claude Code there (`curl -fsSL https://claude.ai/install.sh | bash`), sign in once
  with `claude`, then run the same `profile add` again.
- **repos ... missing**: the folder does not exist there; ask for the right path.

## After it is created

- The panel shows the new profile on its next refresh (every 15 seconds) or when it opens: `iroost open`.
- `iroost start <name> opus NAME` starts a session there without the panel (`sonnet`, `agy`, `opencode` and `term` too).
- Change a profile with `iroost profile edit NAME` (or **edit this profile** in its heading's menu in the
  panel). It asks the name, for SSH the host, key and port, then the repositories folder, each showing its current
  value: Enter keeps it. Piped answers: an empty line keeps a value, `-` empties it. A new name renames the profile;
  an older profile also starts listing only the sessions inside its repositories folder. It runs `profile test` after.

## Other commands

```sh
iroost profile list          # every profile
iroost profile show NAME     # its settings
iroost profile edit NAME     # change it
iroost profile test NAME     # check it again
iroost profile remove NAME
```
