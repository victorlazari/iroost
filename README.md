<div align="center">

<img src="docs/icon/iroost.svg" width="96" alt="iroost">

<pre>
██████████  ████████      ██████      ██████      ████████  ██████████
    ██      ██      ██  ██      ██  ██      ██  ██              ██
    ██      ████████    ██      ██  ██      ██    ██████        ██
    ██      ██    ██    ██      ██  ██      ██          ██      ██
██████████  ██      ██    ██████      ██████    ████████        ██
</pre>

### **i** · personal stack &nbsp;&nbsp; **roost** · where it all nests

**Every Claude Code, agy and opencode session you run, every tmux and terminal session, on every machine you own, in one clickable roost.**<br>
**Your pull requests right under them. Told when a session needs you. Open it from any browser on your tailnet.**

![macOS](https://img.shields.io/badge/macOS-supported-555?logo=apple&logoColor=white)
![Linux](https://img.shields.io/badge/Linux-supported-555?logo=linux&logoColor=white)
![zsh](https://img.shields.io/badge/zsh-script-4EAA25?logo=gnubash&logoColor=white)
![tmux](https://img.shields.io/badge/tmux-sessions-1BB91F?logo=tmux&logoColor=white)
![Claude Code](https://img.shields.io/badge/Claude_Code-Remote_Control-D97757?logo=anthropic&logoColor=white)
![opencode](https://img.shields.io/badge/opencode-sessions-555)
![Tailscale](https://img.shields.io/badge/Tailscale-in_a_browser-242424?logo=tailscale&logoColor=white)
![Go](https://img.shields.io/badge/Go-panel_and_gateway-00ADD8?logo=go&logoColor=white)

[Quick start](#-quick-start) ·
[Sound familiar?](#-sound-familiar) ·
[Who it is for](#-who-it-is-for) ·
[Before and after](#-before-and-after) ·
[How it works](#-how-it-works) ·
[What you get](#-what-you-get) ·
[Using it](#-using-it) ·
[In a browser](#in-a-browser) ·
[Profiles](#-profiles) ·
[Settings](#-settings) ·
[Something wrong?](#-something-wrong)

</div>

<!-- hero -->
![Animated. On the left, the headline All your AI coding sessions in one clickable roost. On the right, a terminal runs iroost open, reads local and SSH profiles, monitors 3 active agent sessions, checks GitHub for open pull requests, and raises an alert that session atlas needs an answer. A result card appears showing sessions online with their git branch, model, and status marks, noting that sessions run in tmux and survive disconnects.](docs/hero.gif)

<p align="center"><sub>Illustration of iroost managing active agent sessions and pull requests across machines.</sub></p>

```
 iroost ───────────────────────────────────────────────
 3 sessions · 1▶ 1⧗ 1· · 1✱
 oracle-sessions ssh · online · 2 ───────────────────
 ▌ ▸▹▹ billing-portal                   opus · 12m ●
 ▌     Docker dev data export and import
 ▌     ⎇ feat/docker-dev-data +3 · billing-portal
   ·   garden                          sonnet · 2h
       Review the tmux layer
       ⎇ main · garden
 macbook-pro-sessions local · online · 1 ────────────
   ❯   ✱ atlas                           opus · 4m
     ⧗ Do you want to run make test?
     ⎇ feat/fees +7 · atlas





 pull requests victorlazari · gh · 2 ────────────────
   #906 - fix(auth): refresh expired tokens
     silently before they expire - 2h
     ⎇ fix/token-refresh · billing-portal
     ⧗ review required

   #1398 - chore: bump dependencies - 3d
     ⎇ chore/deps · atlas
     ✓ checks passed
 ────────────────────────────────────────────────────
  [≡ menu]  [↻]
```

<p align="center"><sub>iroost, on the left of your terminal. Pick a session and the viewer, on the right, shows it live.</sub></p>

---

## 🪺 Sound familiar?

- You started a long Claude Code task on your server, switched terminals, and forgot to check back for an hour.
- Three terminal windows are running agents across two laptops, and you cannot tell which one is blocked on a prompt.
- An agent asked *"Do you want to run make test?"* thirty minutes ago while you were reviewing a pull request in your browser.
- You accidentally closed a terminal tab or lost an SSH connection, killing the active run.
- You stepped away from your desk and wanted to check on a build from your phone without clumsy SSH setups.

---

## 🎯 Who it is for

### A good fit if

- You run Claude Code, agy or opencode across multiple folders, git branches, or SSH servers.
- You rely on tmux so tasks keep running when you close your laptop or disconnect.
- You want a single split view with instant chimes and desktop alerts when an agent asks for input.
- You want to monitor and control your agent sessions from your phone over Tailscale.

### Not for you if

- You only run a single agent session at a time in a default terminal tab.
- You prefer full graphical desktop IDE windows over keyboard-driven terminal workflows.

---

## ⚡ Before and after

<!-- before-after -->
![Animated before and after. Before: five cards show common terminal headaches: tabs scattered across local and SSH servers, an agent paused silently 30 minutes ago asking for input, work lost when a terminal window closed, jumping between browser PR pages and terminals, and zero visibility from a phone. A green wipe reveals After: iroost open connects every session in a split view, rings a chime when an agent asks a question, preserves work in tmux, displays open pull requests in the sidebar, and offers private Tailscale browser access.](docs/before-after.gif)

<p align="center"><sub>Illustration of managing multiple AI sessions without and with iroost.</sub></p>

---

## 🧭 How it works

<!-- how-it-works -->
![Animated diagram of four steps, left to right. 1, Add machines: iroost profile add for local folders or SSH hosts, saved in config. 2, Run agents: Claude Code, agy, opencode in persistent tmux sessions. 3, highlighted, View and switch: iroost open split layout, arrow keys preview live, Enter to type directly. 4, Stay alerted: tone and desktop alerts, asterisk on waiting rows, Tailscale browser via w. Below, a loop line notes that pressing w opens the roost on your phone over Tailscale.](docs/how-it-works.gif)

<p align="center"><sub>Illustration of the four-step loop behind iroost.</sub></p>

1. **Add your machines**: Configure local repository directories and remote servers over SSH with `iroost profile add`. Profiles stay private in `~/.config/iroost`.
2. **Run agents persistently**: Claude Code, agy and opencode run inside tmux on each machine, so conversations survive client disconnects.
3. **View in one roost**: `iroost open` lists every session and pull request. Arrow keys preview live in the right pane; Enter attaches your keyboard directly.
4. **Stay alerted anywhere**: An agent waiting for input gets an `✱` mark, plays a sound, and sends a system notification. Press `w` to access the exact same roost from any browser on your Tailscale network.

```mermaid
flowchart LR
    you(["You"]) --> panel["iroost<br/>(the panel, on the left)"]
    panel -- "pick a session" --> viewer["Viewer<br/>(on the right)"]
    panel -- "list, every 15s" --> machines
    viewer -- "tmux attach" --> machines
    subgraph machines ["Your machines (profiles)"]
        local["This computer"]
        ssh["Servers over SSH"]
    end
    machines --> claude["Claude Code and opencode<br/>in tmux sessions"]
    claude -. "Remote Control" .-> phone["claude.ai/code<br/>and your phone"]
    panel -- "your open PRs, every minute" --> github["GitHub<br/>(gh)"]
    panel -- "a session needs you" --> alert["✱ on its row,<br/>a tone, a notification"]
    browser(["A browser on<br/>your tailnet"]) -- "Tailscale (HTTPS)" --> gw["Login gateway<br/>(allowlist + password)"]
    gw -- "ttyd" --> panel2["Its own iroost<br/>on the same sessions"]
    panel2 --> machines
```

- Each **machine** keeps its Claude Code and opencode sessions in **tmux**, so they run whether iroost is open
  or not.
- **iroost** (the list on the left) asks every machine for its sessions at once (one shared SSH connection per server), and asks
  GitHub for your open pull requests. When a session finishes its reply or asks you something, it marks it,
  plays a tone and shows a system notification.
- The **viewer** attaches to the session you pick. Leave it with `Ctrl-b d`, and the session keeps going.
- **In a browser**, `tailscale serve` publishes a login gateway on your tailnet; past it, each browser gets its own
  iroost and viewer, on the same tmux sessions ([docs/remote.md](docs/remote.md)).

---

## 🪺 The name

| | |
|---|---|
| **i** | *your personal stack*: your machines, your agents, your repositories, your pull requests. Yours, not a team's dashboard. |
| **roost** | *the nest*: the one place where all your tmux sessions, terminal sessions, Claude Code, agy and opencode agents and GitHub pull requests come home to. |

Type `iroost` and it suggests what to do; type `iroost open` and the app opens.

---

## 🚀 Quick start

```sh
curl -fsSL https://raw.githubusercontent.com/victorlazari/iroost/main/install.sh | bash
```

That downloads one program, `iroost`, into `~/.local/bin`, checks it against the release's checksum, and starts the
setup:

```sh
iroost setup
```

The setup asks a few questions, one at a time, and takes about three minutes. Nothing is installed or changed
until you say yes. `b` goes back, `?` explains the screen, `q` stops and keeps your answers: `iroost setup` again
carries on from there. When it is done:

```sh
iroost open
```

Other ways to get it:

| | |
|---|---|
| Homebrew | `brew install victorlazari/iroost/iroost`, then `iroost setup` |
| By hand | download `iroost-<system>-<processor>` and `checksums.txt` from the [latest release](https://github.com/victorlazari/iroost/releases/latest), check it (`shasum -a 256 -c checksums.txt --ignore-missing`), `chmod +x` it and move it to a folder on your `PATH` as `iroost` |
| From source | `git clone https://github.com/victorlazari/iroost.git && cd iroost && ./install.sh --from-source` (needs Go) |

iroost needs **tmux**; the setup offers to install it. Everything else is optional and the setup asks first.
If anything is off, `iroost doctor` tells you what is wrong and how to fix it, and `iroost doctor --fix` offers to
fix it. Typing only `iroost` (no command) lists what to try.

### Updating

Run the same line again (or `brew upgrade iroost`): it replaces the program and keeps your profiles and answers.
`iroost version` says which release you have.

### If you installed by cloning (before version 3)

Your `iroost` is a link into your clone. It keeps working: after `git pull`, `bin/iroost` builds the new program
by itself the first time you run it (Go is needed for that, as before). To stop needing the clone and Go, run
`./install.sh` in it once: it replaces the link with the downloaded program. Then `iroost close` and `iroost open`,
so every open panel runs the new program. Your profiles, layout and cache are untouched.

---

## ✨ What you get

| | |
|---|---|
| 🖥 **All your machines** | This computer and any server over SSH, each one a *profile*. A machine that does not answer is marked, and holds nothing else up. |
| 📋 **Every session, at a glance** | Three lines each: its state (a chevron `▸▹▹` while it works, `❯` when it waits on you, `✓` answered, `✕` exited, `·` idle; `IROOST_MOTION=on` makes the chevron run and the `❯` blink, at the cost of some missed keys and clicks while a session works; `✱` finished or asking since you last looked), name, model and age; what Claude is doing, or the question it is waiting on; its git branch and folder. |
| 🤖 **agy and opencode too** | New `agy` (`--dangerously-skip-permissions`) and `opencode` (`--auto`) sessions start from the same keys, menus and shortcuts, and are listed and alerted like Claude's (models `agy` and `opencode`). |
| 🔔 **Told when it's your turn** | When a session finishes its reply or asks you something, its row gets `✱`, a tone plays and your system shows a detailed notification with the tmux session name, profile, repo/branch, and the exact agent request or completion summary (macOS and Linux). On a Mac, once `iroost doctor --fix` has made iroost's notification app and you have clicked its test, a click on a notification opens that session in the open iroost. Looking at it in the viewer clears the mark. |
| 🔀 **Your pull requests** | Below the sessions, the open PRs of the GitHub account on this computer, found by itself. `✓` checks passed · `✗` failed or changes requested · `⧗` running or waiting for review · `◌` draft. When the sidebar is full, they stay at the bottom with their own scrollbar: the mouse wheel over them moves only them. |
| 👆 **Click to view** | Click a session and the viewer on the right shows it, live, with your keyboard in it. The arrow keys only show it; Enter moves the keyboard there. |
| 🖱 **Right-click menus** | On a session: links, copy, rename, end. On a PR: open it, ask Claude to review it or fix its checks, merge. |
| 📱 **Remote Control** | Every session is also on your phone and at claude.ai/code. |
| 🌐 **iroost in a browser** | One key publishes the whole roost to your tailnet, behind your Tailscale login and a password: use it from another laptop or a phone, as here. See [docs/remote.md](docs/remote.md). |
| 🐾 **A Pokémon for every session** | Each session gets one of the first 151, from a hash of its name, kept until the session ends and changeable with `p`. Its mood is the state iroost already tracks: `!` waiting on you, `✓` finished and not looked at yet, `zZz` idle for 3 minutes. Half-block sprites beside each card (text tags without ImageMagick), turned on or off from `[≡ menu]` in the footer; and in a browser a strip where they walk, stroll and sleep. See [docs/pokemon.md](docs/pokemon.md). |
| 🛟 **Sessions survive** | If Claude, agy or opencode exits (two Ctrl-Cs, Claude's `/exit`, a crash), the session stays. Enter resumes the same conversation. |
| ✂️ **Copy just works** | Drag to select, Ctrl-C, and it's on your clipboard: in any terminal, from any machine. |

---

## 🎮 Using it

### The list

| Do this | And this happens |
|---|---|
| **click** a row | the session shows in the viewer, and the keyboard moves there |
| `↑` `↓` | the session shows in the viewer; the keyboard stays in the list |
| **enter** or double-click | you type in that session (on a PR: it opens in the browser) |
| **right-click**, or `m` | the row's menu |
| **`[≡ menu]`** (footer) | opens the footer menu list: new Opus / Sonnet / Agy / opencode sessions, refresh, web, full, enable / disable theme, keys, quit (never clips when the sidebar is narrow) |
| **`[↻]`** (footer), or `r` | refreshes sessions and pull requests with a live spinner (`[⠋ refreshing…]` → `[✓ refreshed]`), plus automatic refresh every 15 seconds |
| `n` / `s` | a new Opus / Sonnet session (type a name, or click a repository) |
| `a` | a new Agy session, with `--dangerously-skip-permissions` |
| `c` | a new opencode session, with auto-approve on (`--auto`) |
| `t` | the session in a new Ghostty tab |
| `o` | its Remote Control link (on a PR: the PR) |
| `p` | choose the session's theme: Pokémon, or one of the seven mascot packs (type to narrow, enter or click; the picker previews each mascot at work, waiting, asleep and reacting) |
| `h` | pet the highlighted session's mascot. Clicking the mascot's picture does the same without moving the keyboard. It reacts in its theme's own way, and pets and finished tasks are counted toward ★ (10), ♦ (25 tasks) and ♛ (50 tasks) |
| `x` | ends the session: stops the agent and closes its tmux session (asks first), then shows the first one left |
| `f` | the viewer alone, so a terminal app's own text selection (Termius on a phone) stays inside the session; tap the yellow bar at the bottom to bring the list back |
| `w` | iroost in a browser: turns it on (asks who may come in, copies the URL); while it is on, its menu: copy the URL or the password, who is connected, rotate the password, turn it off |
| `r` | refresh (it also refreshes every 15 seconds) |
| `?` / `q` | all the keys / quit: closes iroost, the viewer and the window |

In a narrow window (a phone, or a tmux layout under `IROOST_NARROW` columns), the list and the session show one at a
time: tap a session to open it, `Ctrl-b d` to come back to the list.

### The viewer

- **`Ctrl-b d`** leaves the session (it keeps running).
- **Ctrl-C** goes to Claude (or opencode), unless text is selected: then it copies.

### The right-click menu

| On a session | On a pull request |
|---|---|
| view it, or view it and type in it | open it, its checks or its files |
| open it in a new Ghostty tab | copy its link or its branch |
| open or copy its Remote Control link | start a session on its repository |
| open its pull request (when its branch has one) | **ask Claude to review it** |
| open its repository on GitHub, or its folder | **ask Claude to fix its failing checks** |
| copy the command that attaches to it | re-run failed checks |
| new Claude or opencode session · interrupt it · rename | mark it ready for review |
| end it: stop Claude, close its tmux session, show the first one left | merge or close it (both ask first) |

A machine's heading has a menu too: new Opus, Sonnet or opencode sessions there, test the machine, edit or remove
its profile (removing asks first; its sessions keep running in tmux, and the viewer moves to another machine's
session), refresh.

### Copying text

> [!TIP]
> In a session: **drag** over the text (Claude highlights it), press **Ctrl-C**, then paste with **Cmd-V**.

- **Cmd-C does not copy inside a session.** Your terminal keeps Cmd-C for its own selection, which is empty while
  Claude has the mouse. Use Ctrl-C.
- **Prefer your terminal's own selection?** Turn mouse reporting off while you select (macOS Terminal: **Cmd-R**;
  Ghostty: hold **Shift**; iTerm2: hold **Option**), then Cmd-C. This also works in the list.

Not copying? See [Copying text](docs/troubleshooting.md#copying-text).

### In a browser

Press **`w`** (or click **`[web]`**) and iroost is published to your tailnet: any browser there, on another laptop
or a phone, opens the URL, types the password and gets its own iroost on the same sessions, with the same keys and
menus. The first time, it asks which Tailscale logins may come in; then it shows the URL and the password, and copies
the URL. While it is on, the summary line ends in `⇄ web`, and `w` opens its menu: copy the URL, copy the password,
who is connected, rotate the password (every browser is logged out), turn it off. In a browser, `w` offers
only the two copies and who is connected, so a browser never cuts off the remote it is using.

Only your tailnet can reach it (never Funnel), only the logins you allow, and only with the password; it turns itself
off after 8 hours, and a browser left idle is logged out after 30 minutes. It needs Tailscale with HTTPS certificates
on, ttyd and Go (the installer offers both); `iroost doctor` checks them. Setup, safety and the details:
**[docs/remote.md](docs/remote.md)**. Something wrong: [Remote, in a browser](docs/troubleshooting.md#remote-panel-in-a-browser).

### From the command line

```sh
iroost                                  # what to try, short (iroost help: every command)
iroost open                             # open the app
iroost run [--model M] [--effort E]     # Claude here, in a new tmux session, attached; listed when here is
                                            # inside a profile's repositories folder
iroost run --agy                        # agy here (--dangerously-skip-permissions), the same way
iroost run --opencode                   # opencode here (auto-approve on), the same way
iroost start PROFILE opus|sonnet|agy|opencode NAME  # a session, without opening the app
iroost attach PROFILE NAME              # this terminal into a session
iroost close                            # close every open iroost; the sessions keep running in tmux
iroost list                             # every session, then your PRs
iroost prs                              # your open pull requests
iroost doctor                           # check everything, with fixes: this computer, GitHub, alerts,
                                            # the remote and every profile
iroost notify                           # a sample alert: the tone and a notification
iroost keys                             # every key
iroost profile list|show|add|edit|test|remove   # your machines (see Profiles below)
iroost remote on [--allow EMAIL[,EMAIL]] [--ttl 8h]  # iroost in a browser, on your tailnet: prints the
                                            # URL and password, copies the URL
iroost remote url|password              # copy its URL / its password
iroost remote status|who                # on or off, until when, its logins / who is signed in now
iroost remote rotate                    # a new password: every browser is logged out, the URL stays
iroost remote off                       # unpublish it and stop it all (docs/remote.md)
iroost remote build                     # build the login gateway now (remote on does it when needed)
iroost splash                           # the opening animation
iroost version                          # the version
```

Your shell also gets shortcuts:

- **`cl-opus`** / **`cl-sonnet`**: Claude in the folder you're in, inside a new tmux session, so iroost lists it
  when that folder is inside a profile's repositories folder (a profile lists only the sessions there). If you
  already have your own `cl-opus` or `cl-sonnet`, yours stay; point them at `iroost run` to get the same.
- **`cl-agy`**: agy, with `--dangerously-skip-permissions`, the same way (`iroost run --agy`), listed under the
  same rule. Yours wins here too.
- **`cl-opencode`**: opencode, with auto-approve on, the same way (`iroost run --opencode`), listed under the
  same rule. Yours wins here too.
- **`cl-<profile>-opus NAME`** / **`cl-<profile>-sonnet NAME`** / **`cl-<profile>-agy NAME`** / **`cl-<profile>-opencode NAME`**: a session on that
  profile's machine.

> [!NOTE]
> iroost only sees sessions that run **inside tmux**. A plain `claude` in a terminal tab never shows up: start
> it with `cl-opus`, `iroost run`, or the list's `n` / `s` (`agy`: `cl-agy` or `a`; `opencode`: `cl-opencode` or `c`).

---

## 🗂 Profiles

A profile is a machine. Add one by answering a few questions:

```sh
iroost profile add
```

Or in one line:

```sh
iroost profile add my-mac --local --repos ~/Github/my-repositories
iroost profile add my-server --ssh user@host --key ~/.ssh/my.key --repos '~/my-repositories'
```

A profile lists only the sessions inside its `--repos` folder, so **one machine can have several profiles**, one
folder each, and every session shows once:

```sh
iroost profile add personal --local --repos ~/Github/personal
iroost profile add work --local --repos ~/Github/work
```

Or just ask Claude: *"create a new iroost profile"* ([the guide it follows](docs/profiles.md)).

| Command | What it does |
|---|---|
| `iroost profile list` | your profiles |
| `iroost profile test NAME` | reaches it and checks tmux, Claude, opencode and the folders |
| `iroost profile show NAME` | what it holds |
| `iroost profile edit NAME` | asks its questions again, each showing the current value |
| `iroost profile remove NAME` | removes it |

A session named like a folder in `--repos` opens inside it: `billing-portal` opens in
`~/Github/my-repositories/billing-portal`.

> [!IMPORTANT]
> **Profiles stay private.** They live in `~/.config/iroost/profiles/`, never in this repository: they hold
> hosts and key paths.

An SSH machine needs **tmux** and **Claude Code** (signed in) installed there; **opencode** is optional, for
opencode sessions. `iroost profile test NAME` tells you if something is missing.

---

## 📦 What the installer does

`install.sh` is a bootstrap of about 40 lines, for macOS and Linux (bash 3.2 and later). It does three things:

1. finds your system and processor and downloads `iroost-<system>-<processor>` from the latest release;
2. checks the download against the release's `checksums.txt`, and installs nothing when they differ;
3. moves it to `~/.local/bin/iroost` and starts `iroost setup`.

It installs no packages and edits none of your files. Everything else is the setup's, one screen and one yes at
a time: the helper programs (tmux; optionally gh, Claude Code), your first profile, GitHub sign-in, other
computers, a sound for alerts, and the lines in your shell's startup file.

| Option | What it does |
|---|---|
| `./install.sh --from-source` | builds the checkout it is in with Go, and downloads nothing |
| `./install.sh --no-setup` | installs only; run `iroost setup` yourself |

To remove iroost: `iroost setup --undo` takes the lines it added out of your shell's startup file; then delete
`~/.local/bin/iroost`. Your profiles stay in `~/.config/iroost` (delete that folder to remove them).

A release is made for every change merged into `main`: four programs (macOS and Linux, arm64 and amd64), their
`checksums.txt`, and the Homebrew formula `iroost.rb`.

---

## ⚙ Settings

Set these in your shell, for example in `~/.zshenv`:

| Setting | Default | What it does |
|---|---|---|
| `IROOST_PANEL_WIDTH` | `56` | the list's width, in columns |
| `IROOST_NARROW` | `86` (the list's width + 30) | a tmux layout narrower than this (a phone) shows the list or the session, one at a time; `0` never does |
| `IROOST_MENU_BUTTON` | `right` | `left` opens menus with the left button |
| `IROOST_PRS` | `1` | `0` hides the pull requests |
| `IROOST_POKEMON` | `sprite` | `sprite`: a sprite beside each card (downloaded and cut by iroost itself when first needed; the panel is 66 columns wide unless `IROOST_PANEL_WIDTH` says otherwise); `text`: a mood and the Pokémon's name on each card; `off`: no Pokémon. Set, it wins over the footer's `[...]` menu, which keeps its choice in `~/.config/iroost/pokemon` |
| `IROOST_POKEMON_SLEEP` | `180` | seconds idle before a Pokémon sleeps (`zZz`) |
| `IROOST_POKEMON_IMAGES` | `auto` | in Ghostty and kitty (outside tmux) the sprites are real pictures (Kitty graphics); `0` always half blocks, `1` pictures wherever the terminal has them |
| `IROOST_SOUND` | `1` | `0` turns the alert tone off; a sound file's path plays that instead. Unset, the setup's answer (`sound=` in `~/.config/iroost/settings.conf`) decides |
| `IROOST_NOTIFY` | `1` | `0` turns the system notifications off (the `✱` stays) |
| `IROOST_SPLASH` | `1` | `0` skips the opening animation |
| `IROOST_SPLASH_SECONDS` | `5` | how long the animation lasts |
| `IROOST_PANEL` | `1` | `0` stops iroost opening with Ghostty |
| `IROOST_COLORS` | `terminal` | the panel's colors. `terminal` draws with your terminal's own theme (Ghostty's `theme =`), light or dark, and changes with it; or a theme of its own, with its background: `tokyo-night`, `tokyo-night-day`, `monokai`, `monokai-pro`, `monokai-light`, `catppuccin-mocha`, `catppuccin-latte`, `gruvbox-dark`, `gruvbox-light`, `nord`, `dracula`. A named theme also colors every session's tmux pane (background, text and its sixteen colors), so Claude Code follows it once its `/theme` is an "ANSI colors only" one; picking `terminal` in the menu gives the panes their own colors back. The menu previews each theme as you move through it. Set, it wins over the footer's `🎨 color theme` menu, which keeps its choice in `~/.config/iroost/colors` |
| `IROOST_CLICK_FOCUS` | `on` | a click on a session shows it and moves the keyboard to its terminal; `off` only shows it (a double-click or enter still moves the keyboard). Set, it wins over the footer's `⌨ click moves keyboard` menu line, which keeps its choice in `~/.config/iroost/click-focus` |
| `IROOST_MOTION` | on | `off` stills the status glyphs and the mascots |
| `IROOST_MASCOT_THEME` | pokemon | the theme new sessions get: `birds`, `cats`, `space`, `plants`, `weather`, `monsters`, `ocean`, a pack of your own from `~/.config/iroost/mascots/` ([docs/pokemon.md](docs/pokemon.md)) or `pokemon`. `p` changes one session |
| `IROOST_POINTER` | off | `on` asks the terminal for the pointer's every move (Ghostty, kitty, iTerm2 and most others report it): a mascot perks up under the pointer |
| `IROOST_CONFIG` | `~/.config/iroost` | where your profiles live |
| `IROOST_REMOTE_TTL` | `8h` | how long iroost in a browser stays on (`remote on --ttl` wins over it): `8h`, `90m`, `1h30m` |
| `IROOST_REMOTE_IDLE` | `30m` | a browser that sends no input for this long is logged out and its session ends |
| `IROOST_REMOTE_NOTIFY` | `1` | `0` turns off the remote's alerts (logins, wrong passwords); `IROOST_NOTIFY=0` does not |
| `IROOST_REMOTE_PWLEN` | `16` | the remote's password length, 12 at least |

---

## 🛟 Something wrong?

Run this first:

```sh
iroost doctor
```

Then see **[docs/troubleshooting.md](docs/troubleshooting.md)**: every common problem, and how to fix it.

### The panel

The list, its menus and its prompts are drawn by iroost itself, in one process that owns its terminal. It asks the
machines in the background, so a slow machine or a slow click never holds up a key, a click or the wheel. A menu
or a prompt opens over the list, in the same window: type to narrow a list, `↑` `↓` and `enter` or a click to choose,
`esc` to close. `iroost list` and `iroost prs` print the same rows.

---

## 🧱 Inside the repository

```
cmd/iroost/                     the program: it finds the command; help.txt is `iroost help`
internal/                       one package per part:
  layout                        open, the viewer, the tmux layout and the Ghostty split, close
  panel, render, panelcmd       the list (Bubble Tea): the model, its menus and prompts; rows, frames, overlays
  theme                         the panel's color themes: the terminal's own by default, or Tokyo Night, Monokai...
  session, profilecmd, profile  start, run, attach; `iroost profile`; the profile files and layout.conf
  setup, doctor, check          the guided setup, the doctor, and the shape of one check with its fix
  remote, gateway               `iroost remote`, and its login gateway (`iroost remote serve`, standard library only)
  notify, splash, art, pokemon  alerts (and the app a Mac's notifications come from), the opening animation, the
                                Pokémon theme and its art cutter
  collect, machine, prs, alert, viewer, tmuxctl, spotify, legacy
                                the session scan, running sh on a machine, pull requests, alert-once, the viewer's
                                pick rules, the browser title, Spotify, and the panel's bridge to the state files
scripts/                        the POSIX sh sent to a profile's machine, embedded in the program
bin/iroost                      a shim for installs that link into a clone: builds and runs the program
install.sh                      the bootstrap: download, check, install, `iroost setup`
.github/scripts/                the version rule, the release's files (build-release.sh) and the Homebrew formula
tests/                          the bootstrap and a stand-in release server, the shim, the release's files, the
                                command line, orphaned panels, the session scan, the version rules, and the panel
                                under a terminal (panel-go.py)
docs/icon/                      the icon: the drawing and the picture the app's icon is made from
docs/troubleshooting.md         problems and their fixes
docs/remote.md                  iroost in a browser, over Tailscale: setup, safety, turning it off
docs/profiles.md                how to create a profile (for people and AI assistants)
docs/*-options.html             the designs considered: splash, sidebar, PR section, menus
skills/iroost-profiles/         the Claude Code skill that creates profiles
AGENTS.md                       pointers for AI assistants working here
```

## 🤝 Contributing

Changes are welcome. Before opening a pull request:

```sh
go vet ./... && go test -race ./...    # every package; tests that need tmux start their own server
/bin/bash -n install.sh                # it must run on macOS's bash 3.2
for f in bin/iroost scripts/*.sh; do sh -n "$f"; done
sh tests/next-version.sh && sh tests/shim.sh && bash tests/bootstrap.sh && sh tests/release-build.sh
sh tests/cli.sh && sh tests/collector.sh && sh tests/refresh-state.sh && sh tests/freeze.sh   # need tmux
python3 tests/panel-go.py              # the panel under a terminal: keys, the wheel, menus, new, rename and end
```

Every test uses a temporary home folder and its own tmux server: none reads your profiles or touches your sessions.
Scripts sent to a profile's machine run as POSIX `sh`. [AGENTS.md](AGENTS.md) has the rest.

<div align="center">
<sub>Made for people who run Claude Code everywhere.</sub>
</div>

## 🐾 Credits

The Pokémon idea comes from [herdr-pokemon-agents](https://github.com/mathieucroset/herdr-pokemon-agents). Sprites are
[PMD SpriteCollab](https://github.com/PMDCollab/SpriteCollab) by the PMDCollab artists, CC BY-NC 4.0 (per-sprite credits
in their repository); they are downloaded when first needed and never shipped here. Pokémon and all related names are
trademarks of Nintendo, Creatures and GAME FREAK; this is an unofficial fan feature, not affiliated with them.
