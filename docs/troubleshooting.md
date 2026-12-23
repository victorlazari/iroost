# Troubleshooting

**Start here.** This checks everything the panel needs and says how to fix what is missing:

```sh
iroost doctor
```

Still stuck? Find your problem below. Each one is: what you see, why, and the fix.

- [Installing](#installing)
- [Opening the panel](#opening-the-panel)
- [Machines and sessions](#machines-and-sessions)
- [The viewer](#the-viewer)
- [Copying text](#copying-text)
- [Pull requests](#pull-requests)
- [Alerts](#alerts)
- [Mouse and menus](#mouse-and-menus)
- [Looks wrong](#looks-wrong)
- [Remote panel (in a browser)](#remote-panel-in-a-browser)
- [Pokémon](#pokémon)
- [Starting over](#starting-over)

---

## Installing

### `iroost: command not found`

The command lives in `~/.local/bin`, which your current terminal may not have on its PATH yet.

**Fix:** open a new terminal, or run `source ~/.zshrc`. Still missing? Run `./install.sh` again: it adds the PATH
line to your shell.

### `Homebrew is needed on macOS`

The installer uses Homebrew to install tools on a Mac.

**Fix:** install it from [brew.sh](https://brew.sh), then run `./install.sh` again.

### `Go is still missing: install it …`, or `the panel did not build: …`

The panel is a Go program, built from this clone by `./install.sh`.

**Fix:** install Go (`brew install go`, or your distribution's `golang` package), then run `./install.sh` again. When
it says the panel did not build, the text after the colon is Go's own error: `go version` must be at least the
version on the `go` line of `go.mod`, and the first build needs the network to download its modules.

### `lzr1-panel: command not found`, or my `LZR1_*` settings do nothing

lzr1-panel is now **iroost**. Run `./install.sh` again in the folder you cloned: it moves `~/.config/lzr1-panel` to
`~/.config/iroost` (profiles, layout, remote settings) and the cache with it, and replaces the old command, skill link and
shell hook. Then use `iroost open`. Settings were renamed too: `LZR1_SPLASH` is `IROOST_SPLASH`, `LZR1_NOTIFY` is
`IROOST_NOTIFY`, and so on; edit your own shell files (`~/.zshrc`, `~/.zshenv`) for any `lzr1-panel` or `LZR1_` left. The
installer says when it left an old folder because the new one already exists: merge them by hand, then delete the old one.

---

## Opening the panel

### `cannot script Ghostty` or `cannot split the Ghostty pane`

On macOS the panel splits your Ghostty window, which needs permission to control Ghostty.

**Fix:** open **System Settings → Privacy & Security → Automation** and allow your terminal to control **Ghostty**.
Then run `iroost open` again.

### It opens as a tmux layout instead of a Ghostty split

The split only happens when you run it **in Ghostty, outside tmux**.

**Fix:** run `iroost open` in a plain Ghostty window. Inside tmux, or in another terminal, the tmux layout is
expected and works the same way.

### The panel opens every time I open Ghostty, and I don't want that

**Fix:** add `export IROOST_PANEL=0` to `~/.zshenv`, or run `./install.sh` again and answer no to that question.

### The panel's window says `iroost: the panel (bin/iroost-panel) is not built …`, and `press a key to close`

iroost builds `bin/iroost-panel` by itself when it is missing, and again after `git pull` when its source is newer.
It could not, and it shows nothing else in the panel's place. The sentence says which case it is:

- **`… and Go is not installed`**: install Go (`brew install go`, or your distribution's `golang` package), then run
  `./install.sh` in your clone.
- **`the panel did not build …`**: run `go build -o bin/iroost-panel ./cmd/iroost-panel` in your clone and read its
  error. `go version` must be at least the version on the `go` line of `go.mod`; the first build needs the network.
- **`IROOST_PANEL_BIN names …, which is not a program`**: that variable names another panel binary, and iroost runs it as it is,
  never building it. Remove it from your shell's startup file, or point it at a file that exists.

Press a key to close the window, fix it, then `iroost open`. `iroost doctor` shows the same sentence under "this
computer". `iroost list` and `iroost prs` print through the same program, and stop with the same sentence.

### The panel's terminal looks wrong after it stopped (no cursor, clicks print text)

The panel puts the terminal back as it found it when it ends, also on Ctrl-C. Killed with `kill -9`, it cannot.

**Fix:** run `reset` in that terminal, or close it. Then `iroost open`.

### The opening animation is too long

**Fix:** press any key to skip it. `IROOST_SPLASH_SECONDS=2` shortens it, `IROOST_SPLASH=0` turns it off.

### The opening animation flashes or jumps in Ghostty

In an older version, a `local` variable redeclared inside the splash loop printed to the terminal outside synchronized
update mode (`\e[?2026h`) once the logo appeared, scrolling the alternate screen by a line before each redraw, and each
frame cleared all rows before drawing.

**Fix:** update the panel (`git pull` in the iroost folder). `IROOST_SPLASH=0` skips the animation altogether.

---

## Machines and sessions

### A machine is missing from the list

A machine that does not answer is still listed, with a heading that says `not answering`. A profile with no heading
at all is one the panel has not loaded or not asked yet.

**Fix:** run `iroost profile test NAME`. Then check:

- **Can you SSH to it?** Run `ssh user@host` yourself once. The panel never types passwords: the machine must
  accept your SSH key, and its host key must already be known (the first `ssh` asks you to accept it).
- **The right key?** `iroost profile show NAME` shows the key file it uses.
- **Is tmux there?** `profile test` says `tmux: missing` if not. Install it on that machine.

### `Claude Code not found on that machine`

Claude Code is not installed there, or not where the panel can find it.

**Fix:** install it on that machine (`curl -fsSL https://claude.ai/install.sh | bash`), run `claude` there once to
sign in, then add the profile again. Or point to it: `--claude /path/to/claude`.

### A new session does not start

**Fix:** start it from a terminal to see the error:

```sh
iroost start PROFILE opus NAME
```

The usual causes:

- **Claude is not signed in on that machine.** Run `claude` there once.
- **The name has `.`, `:`, `/` or `|`.** Session names cannot.
- **A session with that name already exists.** The panel shows the existing one instead.

### A new session is stuck on "Do you trust this folder?"

The panel answers this for you only when the session opens in one of your repositories.

**Fix:** answer it in the viewer (click the session, then Enter). It only asks once per folder.

### My Claude session is not in the panel

The panel only lists sessions that run **inside tmux**. A `claude` started straight in a terminal tab is invisible
to it.

**Fix:** start sessions with `cl-opus` / `cl-sonnet` / `cl-opencode` (installed by `./install.sh`), `iroost
run`, or the panel's `n` / `s` / `c`. To move a running conversation over, quit it (`/exit`), then in the same folder:

```sh
iroost run --model opus --continue
```

Your own `cl-*` aliases can do the same: make them call `iroost run --model MODEL --effort EFFORT -- "$@"`.

### The same session shows under two profiles

Both profiles point at the same machine, and at least one was made by an older version, which listed every session
on its machine (no `only=` in `iroost profile show NAME`).

**Fix:** edit the profile (press Enter at each question): an edited profile lists just the sessions inside its
repositories folder.

```sh
iroost profile edit NAME
```

### A session is missing from its profile

A profile with `only=` lists just the sessions whose folder is inside it. `iroost profile show NAME` shows it.

**Fix:** start the session inside that folder, or add a profile for the folder it runs in.

### A session opened in the wrong folder

A session opens in a repository only when its name matches a folder in the profile's `repos` exactly
(`lerian-clients` → `repos/lerian-clients`). Any other name opens in `root`.

**Fix:** use the folder's exact name, or click the repository in the new-session list.

### I closed Claude by accident

The session is still there.

**Fix:** press **Enter** in it to resume the same conversation. To really close it, type `end` and Enter, or press
`x` in the panel.

The same goes for opencode: its session waits on `opencode exited. Enter: resume this conversation`.

### opencode sessions do not start on a machine

`c` or `[+opencode]` shows nothing new, or `start` says `opencode exited right after start`.

**Fix:** run `iroost profile test NAME`. Its `opencode:` line shows the opencode the panel starts there, or
`not installed`:

- **Not installed.** Install it on that machine (`brew install sst/tap/opencode`, or see
  [opencode.ai](https://opencode.ai)), then run `iroost profile edit NAME` and press Enter through its
  questions: a profile with no `opencode=` line gets the opencode it finds there. Installed somewhere else: add an
  `opencode=/path/to/opencode` line to the profile. tmux starts it with a bare PATH, so the profile needs its full
  path.
- **Installed, but it exits.** Start it from a terminal and view the session: opencode's error shows above its
  resume prompt. Usually it has no provider yet: run `opencode auth login` on that machine.

```sh
iroost start PROFILE opencode NAME
```

### An opencode session shows the wrong state

The panel reads opencode's screen: `esc interrupt` in its bottom bar is working (`▶`), its question dialog
(`enter submit`) or `opencode exited` is waiting on you (`⧗`), anything else is idle (`·`). These markers follow
opencode **2.0.32**'s screen; a newer version may change them, and the row (and its alerts) then go wrong.
`Permission required` also counts as waiting, but is unverified: with auto-approve on, 2.0.32 never showed it.

**Fix:**

- Check `opencode --version` on that machine. If it is newer and the glyphs are wrong, look at its screen
  (`tmux capture-pane -p -t '=NAME:'`) and update the markers in `LIST_SCRIPT` (`bin/iroost`).
- An opencode started by hand inside tmux is read as Claude, so it mostly shows idle. Start opencode sessions with
  `c`, `cl-opencode` or `iroost run --opencode`.

---

## The viewer

### The viewer says "pick a session" and stays empty

**Fix:** click a session in the panel. If you left it with `Ctrl-b d`, click it again or press Enter on it.

### The viewer is stuck on "starting NAME ..."

The viewer waits like this only for a session the panel has just created, for up to 30 seconds, and a click on
another session ends the wait. A session that ended moves the viewer to the first one left by itself.

**Fix:** click another session. Still stuck? You are on an older version: quit the panel (`q`), update
(`git pull` in the iroost folder) and run `iroost open` again.

### The viewer says a machine is not answering

`NAME is not answering. SESSION keeps running there.` The viewer could not reach the machine: the link is down, the
machine is asleep or off, or SSH refuses. Nothing was ended. The viewer stays on that session, tries again after 3
seconds and then every 10, and moves at once when you pick another row.

**Fix:** click its row to try now. Still the same? Run `iroost profile test NAME`.

After a dropped link, the machine may keep the viewer's old terminal attached for a while. Another terminal attached
to that session can then see it at the old viewer's size, until the panel shows it again.

### I closed the viewer pane

**Fix:** click another session, or press Enter on one. The viewer comes back.

### My keyboard is stuck in the viewer

**Fix:** press **`Ctrl-b d`** to leave the session, or click the panel.

### Ctrl-C does nothing in Claude

With text selected, Ctrl-C copies it instead of reaching Claude.

**Fix:** click once in the viewer to clear the selection, then press Ctrl-C.

### Multi-line input in Claude Code grows below the bottom of the viewer instead of scrolling

Claude Code grows its input box downward until it reaches the bottom row of the session's tmux window, and only starts
scrolling the input box once it hits that row. When the tmux window is taller than your viewer pane—because a taller
second window is attached to the same session, or a previous `iroost` tmux layout was left running in the background when
a terminal window was closed without pressing `q`—the bottom rows of the session sit below the viewer's edge, and new
lines disappear there.

The panel now sets `window-size smallest` on sessions, marks its tmux layouts `destroy-unattached on`, and cleans up
any unattached `iroost-*` layouts when `iroost open` runs.

**Fix:** quit the panel (`q`) and run `iroost open` again (or pick the session again in the panel so its viewer
refreshes the session's window size).

---

## Copying text

### How copying works in a session

Claude Code handles the mouse itself, so copying goes through Claude, in any terminal and from any machine:

1. **Drag** over the text: Claude highlights it.
2. Press **Ctrl-C**: it is on your clipboard.
3. **Cmd-V** (or Ctrl-Shift-V on Linux) pastes it, as usual.

**Cmd-C does not copy there.** Your terminal keeps Cmd-C for its own selection, which stays empty while Claude
has the mouse. Use Ctrl-C.

### I select, press Ctrl-C, and nothing is copied

Claude sends the copy to the terminal as an escape code (OSC 52). Some terminals, such as macOS Terminal, ignore
it, so the panel's tmux takes the copy and puts it on the clipboard itself. That is set up when the panel opens
and when the viewer attaches to a session.

**Fix:**

1. Quit the panel (`q`) and run `iroost open` again, then pick the session.
2. Select, Ctrl-C, then paste somewhere to check.
3. On Linux, the panel needs `wl-copy` (Wayland) or `xclip` (X11) installed, or a terminal that supports OSC 52.

### Paste gives me old text

The copy did not happen, so the clipboard still holds what was there before. See the answer above.

### I want to select with my terminal instead (and use Cmd-C)

Turn off mouse reporting while you select:

- **macOS Terminal**: View → Allow Mouse Reporting (**Cmd-R**) to turn it off; Cmd-R again to turn it back on.
- **Ghostty**: hold **Shift** while dragging.
- **iTerm2**: hold **Option** while dragging.

Then Cmd-C copies, as in any terminal. This also works in the panel, which uses the mouse for clicks.

### Ctrl-C does not copy a Shift-selection in Ghostty

**Fix:** run `./install.sh` again and say yes to *"Let Ctrl+C copy selected text in Ghostty"*. Then reload
Ghostty's config with **Cmd+Shift+,**. `iroost doctor` tells you whether it is set.

### Copying from an SSH machine does not work

The copy travels back through SSH to this computer, where the panel puts it on the clipboard. Nothing needs
installing on the server.

**Fix:** as in "I select, press Ctrl-C, and nothing is copied" above.

---

## Pull requests

### The heading says `ssh · 0` though you have open PRs

The panel could not use `gh`, so it fell back to your SSH key, which only finds public PRs. This happened when
`gh` signs in through a `GITHUB_TOKEN` set in your shell's startup files: Ghostty starts the panel's split without
them. The panel now passes `GITHUB_TOKEN` and `GH_TOKEN` on, and a short `gh` failure keeps the last list.

**Fix:** quit the panel (`q`) and run `iroost open` again. Still `ssh`? Run `iroost prs` to see the
error, or sign gh in for good with `gh auth login` (it then no longer needs the variable).

### The pull requests section shows `Bad credentials`, `401` or a `{` heading

An old `GITHUB_TOKEN` (or `GH_TOKEN`) is still set where the panel started, and it outranks the login `gh` keeps in
your keyring. Usually you made a new token and ran `gh auth login` again, but tmux still holds the old one: a tmux
server keeps the environment it started with and gives it to every new window. Older versions also put the `401`
reply's lines into the list as if they were pull requests.

**Fix:** update iroost and restart it (`q`, then `iroost open`). It now drops a refused token and uses
`gh`'s own login, and `iroost doctor` says so. To get rid of the old token everywhere, remove it from your shell's
startup files and run `tmux set-environment -g -u GITHUB_TOKEN`.

### The pull requests section is missing

**Fix:** run `iroost prs`. It fetches them right now and says what is wrong. Usually:

- **Not signed in to GitHub.** Run `gh auth login`.
- **No `gh`.** Run `./install.sh` again; it installs it.
- **You hid it.** Remove `IROOST_PRS=0` from your shell.

Without `gh`, the panel finds your account from your SSH key (`ssh -T git@github.com`), but then it lists **public
PRs only**, with no checks or reviews. `gh` is better.

### A pull request is missing, or its status is old

The list refreshes once a minute.

**Fix:** right-click the **pull requests** heading → *refresh the list now*. Still missing? It may be in an
organization that uses single sign-on: run `gh auth refresh` and authorize the organization when GitHub asks.

### It shows the wrong GitHub account

The panel uses the account `gh` is signed in to.

**Fix:** `gh auth status` shows it; `gh auth switch` changes it.

### Merge, re-run or "mark ready" fails

These use `gh` with your account. The error shows in the panel until you press a key.

**Fix:** check that you can do it on GitHub (permissions, branch protection), and that `gh auth status` is fine.

---

## Alerts

`iroost notify` plays the tone and shows a sample notification, and `iroost doctor` says what alerts use on
this computer (its **alerts** section).

### No sound

**Fix:** check, in order:

- **The setting.** `IROOST_SOUND=0` turns the tone off. A file path plays that file: make sure it exists and is
  readable.
- **The player.** macOS uses `afplay`, which comes with the system. Linux uses `paplay` (PulseAudio or PipeWire),
  then `canberra-gtk-play`, then the terminal bell; install `pulseaudio-utils` (Debian/Ubuntu) to get `paplay`.
- **The volume.** The system's output, not muted. On Linux the default tone is
  `/usr/share/sounds/freedesktop/stereo/complete.oga` (the `sound-theme-freedesktop` package).

### A click on a notification opens Script Editor

Without iroost's own app, notifications come from **Script Editor** (through `osascript`), and so does the click. With
`terminal-notifier` installed, a click does nothing.

**Fix:** run `iroost doctor --fix`. It shows what it will run, makes a small app named iroost on this computer and
sends a test. Choose **Allow** when macOS asks, then click the notification.

### No notification on macOS

**Fix:**

- Open **System Settings → Notifications** and allow **iroost** (before the app is made: **Script Editor** or
  **terminal-notifier**). Then run `iroost notify`.
- A **Focus** mode (Do Not Disturb, Work, …) hides them: allow the app there, or turn Focus off.
- `IROOST_NOTIFY=0` turns them off.

### The app is made, but alerts still come from Script Editor

Alerts go through the app only once a click on one of its notifications has been seen. `iroost doctor` says
`iroost.app is made, not clicked yet`.

**Fix:** run `iroost notify`, allow it if macOS asks, and click the notification. If `iroost doctor` says the app is
damaged or from another iroost, run `iroost doctor --fix`.

### A click brings the terminal forward but not the session's tab, or brings nothing forward

Two reasons:

- The panel was started by the iroost you had before the update. **Fix:** press `q` in the panel, then run
  `iroost open`.
- The panel runs in a tmux layout in iTerm, WezTerm or Ghostty. There the click brings the app forward, and iroost
  cannot choose its window or tab: go to it by hand. The viewer already shows the session.

If you ran `iroost open` inside tmux, or in another terminal, a click may bring no app forward. The session still
shows in the panel.

### A click says "iroost is not open"

A click shows the session in a panel that is already open. It does not open a window for you.

**Fix:** run `iroost open`.

### A click leaves the keyboard in the list

The keyboard moves into the session only once the viewer shows it, so it never lands in a pane that shows another
session. A click in the panel or on a notification waits up to 3 seconds for that; a slow or unreachable machine
leaves the keyboard in the list: press Enter on the row to move it.

### The notification still shows the old icon

macOS keeps the icons it has already seen.

**Fix:** log out and in again.

### Removing the notification app

**Fix:** delete `~/.config/iroost/notifier`. Alerts go back to how they came before.

### No notification on Linux

**Fix:**

- **`notify-send`** must be installed: the `libnotify-bin` package on Debian/Ubuntu, `libnotify` elsewhere.
- A **notification daemon** must be running. Desktops (GNOME, KDE) have one; on a bare window manager, run `dunst`
  or `mako`.
- The panel needs **`$DISPLAY`** or **`$WAYLAND_DISPLAY`**: over SSH, or in a tmux started before the desktop,
  there is none, and notifications are skipped. Run the panel from a terminal on the desktop.
- `IROOST_NOTIFY=0` turns them off.

### An alert came late or not at all

The panel samples every session every 15 seconds, so an alert can come up to 15 seconds after the change.

- A reply that starts and ends **between two samples** (idle, then idle again) makes no "finished" alert: the
  panel never saw it working. A question still alerts, since it stays on the screen.
- The session you are looking at in the viewer gets no `✱`, but the tone and the notification still come.
- Alerts only happen while a panel is open (`iroost list` never alerts). The first refresh after opening it
  only learns the states, so a session already waiting does not alert again.

---

## Mouse and menus

### Right-click does nothing, or opens my terminal's own menu

Some terminals keep the right button for themselves.

**Fix:** press **`m`** on the row instead, or switch menus to the left button:

```sh
export IROOST_MENU_BUTTON=left   # in ~/.zshenv
```

### A menu or a prompt does not close, or my keys go to it and not to the list

A menu, a prompt (`new session name`, `end NAME? [y/N]`) and the key legend open over the list, in the panel's own
window, and take the keys while they are open. Letters typed in a menu narrow it.

**Fix:** press **esc** (or click outside the menu) to close it. In a prompt, `esc` cancels and `enter` accepts.

### The panel shows text like `^[[<0;24;10m`, and rows appear twice or on top of each other

Something other than the panel wrote to its terminal, or the panel was killed without putting the terminal back
(`kill -9`). The panel is the only program that reads and writes its terminal, and what a click or a key starts runs
beside it, never in front, so a slow machine cannot cause this.

**Fix:** press **Ctrl-L** in the panel: it redraws the whole screen at once. If the panel is gone and the terminal
prints clicks as text, run `reset` there, then `iroost open`. If it still happens, update (`git pull && ./install.sh`
in your clone) and note what you clicked or pressed just before.

### The status glyphs move, and I want them still

The chevron of a working session runs and `❯` blinks. The panel redraws from what it already has, so this costs no
key, click or turn of the wheel.

**Fix:** `export IROOST_MOTION=off` in `~/.zshenv`, and open the panel again.

### The panel's colors are hard to read, or do not match my terminal's theme

By default the panel draws with your terminal's own sixteen colors, so it changes with Ghostty's `theme =` (light
or dark). Its highlighted row is tinted from the terminal's background; a terminal that does not say what its
background is gets the highlight in reverse video instead.

**Fix:** pick a theme of its own: **[≡ menu] → 🎨 color theme** (Tokyo Night, Monokai, Catppuccin, Gruvbox, Nord,
Dracula, light and dark). It changes at once and is kept in `~/.config/iroost/colors`. To go back, pick
**Terminal's own**. If the menu says `IROOST_COLORS=...` wins, change or remove that line in `~/.zshenv`. A named
theme paints the panel's own background (OSC 11): if it stays your terminal's, check `tmux -V` and update tmux
(tested with 3.8).

### The panel has a theme, but Claude Code in the viewer does not

A named theme also colors each session's tmux pane: its background, its text and its sixteen terminal colors.
Claude Code draws its own colors unless its theme uses the terminal's.

**Fix:** in each Claude Code session run `/theme` and pick **Dark mode (ANSI colors only)**, or **Light mode (ANSI
colors only)** for a light iroost theme. A session that still has its old colors gets the theme at the panel's next
refresh (`r`); picking the theme again in the menu recolors every session at once. To give the sessions their own
colors back, pick **Terminal's own**.

### Clicks do nothing at all

**Fix:** make sure your terminal sends mouse events to programs (in most terminals this is on by default; in
macOS Terminal, check View → Allow Mouse Reporting).

---

## Looks wrong

### Boxes and symbols show as `?` or garbage

The panel needs a UTF-8 terminal.

**Fix:** add `export LANG=en_US.UTF-8` to `~/.zshenv` (on Linux, `C.UTF-8` works too), and use a font with
box-drawing characters (Ghostty's default does).

### The panel is too narrow or too wide

**Fix:** `export IROOST_PANEL_WIDTH=64` (the default is 56).

### A Claude session shows working, waiting or idle wrongly

Sessions that `iroost start` and `iroost run` begin carry Claude Code hooks (`--settings`): a prompt sent or a tool run
sets the tmux session option `@iroost_state` to `work`, a permission or question dialog sets `wait`, the end of a turn
sets `idle`. The session scan prefers `wait` and `idle` from it over what it reads on the screen, and still reads the
screen for `work` (Esc interrupts Claude without a Stop hook), for "Claude exited", and for every session without the
option: older ones, agy, opencode and plain terminals. `tmux show-options -t =NAME @iroost_state` shows it.

**Fix:** end the session and start it again with iroost (a Claude started by hand in tmux has no hooks and is read from
its screen).

### No Remote Control link

The link appears once Claude prints it, a few seconds after the session starts. Remote Control needs Claude Code
signed in with a claude.ai account.

**Fix:** wait a moment and refresh (`r`). If it never appears, run `claude` on that machine and check its sign-in.

---

## Remote panel (in a browser)

The panel in a browser over Tailscale (`w`, `[web]`, `iroost remote`) is described in [remote.md](remote.md).
`iroost doctor` checks its pieces in its "remote" section. Each heading below is the exact text you see: in the
terminal, in `doctor`, in an alert, or on the page in the browser.

### `the gateway did not start: … go to: https://login.tailscale.com/…`, or doctor's `the node is not signed in yet`

By default the gateway is a Tailscale node of its own and must be signed in once. `remote on` waits 60 seconds for it,
then turns everything off and shows the last lines of `~/.cache/iroost/remote/remote.log`, which hold the login link
(or the reason: HTTPS certificates off, no network).

**Fix:** open the link and approve the node, then `iroost remote on` again; or create an auth key in the admin console
and run `TS_AUTHKEY=tskey-... iroost remote on` (the key is only read by the node; iroost never writes it down). The
node's key is then kept in `~/.cache/iroost/remote/node/`, which must stay 0700 (doctor says "the node's folder ... is
0755" when it is not: `chmod 700` it).

### `could not verify your Tailscale identity`, or a 403 for someone who should be allowed

The gateway asks Tailscale who is at the other end of each connection. When it cannot tell (the node's Tailscale lost
its connection), or the device is tagged (it has no user), it refuses: failing closed is deliberate, and a header
claiming to be an allowed login is ignored. The log (`~/.cache/iroost/remote/remote.log`) says which: "cannot tell who it
is" with the reason, or "not allowlisted" with the login.

**Fix:** open the page from a device signed in as an allowed user (not tagged), or add the login with
`iroost remote off`, then `iroost remote on --allow you@example.com,other@example.com`.

### `remote needs Tailscale (tailscale.com/download)`, or doctor's `no Tailscale`

(Only with `IROOST_REMOTE_LISTENER=serve`; the default node does not use this computer's Tailscale.)

Neither `tailscale` is on your PATH nor, on macOS, the app is in `/Applications/Tailscale.app`. The installer never
installs Tailscale: it is a system VPN app.

**Fix:** install it from [tailscale.com/download](https://tailscale.com/download), sign in, then `iroost remote on`
again.

### `Tailscale is not connected (…)`, or doctor's `Tailscale is not running`

The state in brackets is Tailscale's own (`Stopped`, `NeedsLogin`, ...). `doctor` says "not running" when Tailscale
does not answer at all, as when the macOS app is installed but not open.

**Fix:** open Tailscale and connect it (on Linux: `sudo tailscale up`); sign in if it asks.

### `turn on HTTPS in the Tailscale admin console`, or doctor's `HTTPS certificates are off`

The remote's URL is `https://<machine>.<tailnet>.ts.net/<uuid>/`, which needs Tailscale's HTTPS certificates for your
tailnet. They are off by default.

**Fix:** in the admin console, [DNS](https://login.tailscale.com/admin/dns) → **HTTPS Certificates** → enable (MagicDNS
must be on too). Then `iroost remote on` again.

### `Funnel is on for …`

Funnel puts what `tailscale serve` publishes on the public internet. `remote on` refuses to publish while Funnel is on
for this machine's port 443, and turns the remote off if Funnel appears while it is on (the alert
"Funnel appeared; turned off"). When it cannot read `tailscale serve status --json` it refuses too: "could not read
tailscale serve status --json, so cannot check Funnel is off: not publishing".

**Fix:** `tailscale funnel status` shows what is public; `tailscale funnel reset` turns Funnel off (it also clears this
machine's other `serve` settings). Then `iroost remote on`.

### `serve needs root on Linux`, or `tailscale serve failed: …`

On Linux `tailscaled` runs as root, and `tailscale serve` is refused to other users unless you made yourself its
operator. `doctor` says it as "is not Tailscale's operator: tailscale serve needs root". Other `serve failed` reasons
are Tailscale's own words, after the colon.

**Fix:** once, `sudo tailscale set --operator=$USER`, then `iroost remote on`.

### `remote needs ttyd`, or doctor's `no ttyd`

ttyd runs a panel for each browser. The installer offers it (it asks first).

**Fix:** `./install.sh` again and answer yes, or `brew install ttyd` (Linux: `apt install ttyd`, or a release from
github.com/tsl0922/ttyd).

### `remote needs Go to build its gateway`, or `could not build the gateway`

The login gateway (`gateway/`) is built from source with Go, once, by the installer or by the first `remote on`; it is
built again after an update changes its source. The installer says it as "could not build the remote gateway", with
Go's last line. A Go older than the one `gateway/go.mod` names (1.26) downloads the right one by itself, unless
`GOTOOLCHAIN=local` is set or there is no network: then the build fails saying so.

**Fix:** `brew install go` (Linux: your distribution's `golang` package, `golang-go` on Debian/Ubuntu). To see Go's
whole message: `iroost remote build`. With an old Go, unset `GOTOOLCHAIN` (or set it to `auto`) and build again.

### `remote needs jq`, or `remote needs openssl`

`remote` reads Tailscale's status with jq and makes the password with openssl.

**Fix:** `./install.sh` installs both.

### `the gateway did not start: …`

After the colon come the last lines of `~/.cache/iroost/remote/remote.log` and `ttyd.log`, which say why: ttyd
could not start, or the gateway refused its folder or its flags.

**Fix:** read those lines, then `iroost remote off` and `iroost remote on` again. If the gateway is the
problem, `iroost remote build` rebuilds it.

### `takes hours, minutes or seconds, like 8h, 90m or 1h30m`, or `IROOST_REMOTE_PWLEN must be 12 or more`

A setting `remote on` cannot use: `IROOST_REMOTE_TTL`, `IROOST_REMOTE_IDLE` or `--ttl` must be like `8h`, `90m` or
`1h30m`, and more than 0; the password is at least 12 characters. `doctor` names the setting with "remote on refuses
it".

**Fix:** correct it in `~/.zshenv` (or unset it for the default), then open a new terminal.

### `remote on: no login allowed in`, or `not a Tailscale login (like you@example.com): …`

The question "Tailscale logins allowed in" got no answer (Esc leaves the remote off on purpose), or an answer that is
not a login.

**Fix:** answer with the logins exactly as Tailscale shows them (the admin console's Users page, or `tailscale
status`), comma-separated: `you@example.com`, or `name@github` for a GitHub sign-in. Or skip the question:
`iroost remote on --allow you@example.com`.

### `remote is already on (iroost remote off turns it off)`

Only one remote at a time. The status above the message has its URL.

**Fix:** `iroost remote url` copies the URL again, `iroost remote password` the password. To start over:
`iroost remote off`, then `on` (a new URL and password).

### The browser says "signed in to Tailscale as …, not allowed here"

The page reached the gateway, but the device's Tailscale login (shown in the message) is not on the allowlist you gave
`remote on`.

**Fix:** sign that device in to Tailscale as an allowed login, or add the login: `iroost remote off`, then
`iroost remote on` and add it to the answer (it is prefilled with the last one), or
`--allow you@example.com,other@example.com`. The URL changes.

### The browser says "no Tailscale identity: open this from a device signed in to Tailscale as an allowed user"

`tailscale serve` names the person behind each request, but a tagged device (a server, a CI runner) has no person, so
it is always refused.

**Fix:** open the URL from a device signed in to Tailscale with your own login.

### The browser says "Too many wrong passwords: locked until …"

Five wrong passwords in a row from one login lock that login out for 15 minutes. Attempts while locked are refused
without being checked, and still count toward the kill switch below. You get an alert, "LOGIN locked out until HH:MM".

**Fix:** wait until the time shown. `iroost remote password` copies the right password on this computer. If it
was not you, `iroost remote rotate` (a new password; it also ends the lock) or `iroost remote off`.

### The browser says "too many wrong passwords: the remote panel was turned off"

The kill switch: 20 wrong passwords in total, from any logins, turned the whole remote off. The alert says "turned off:
20 wrong passwords", and `iroost remote status` says when.

**Fix:** see who tried in `~/.cache/iroost/remote/audit.log`. When you are sure it was you, `iroost remote on`
again: a new URL and password.

### Back at the login form, though I logged in

The session ended, and the page went back to the login form by itself:

- **Idle logout:** nothing typed, clicked, pasted or resized in that browser for `IROOST_REMOTE_IDLE` (30 minutes by
  default). Watching a long Claude run does not count as input.
- **A rotate** (`iroost remote rotate`, or the `w` menu on the computer) logged every browser out with a new
  password.

**Fix:** log in again (after a rotate, with the new password: `iroost remote password`). To be logged out less
often: `export IROOST_REMOTE_IDLE=2h` before `remote on`.

### A 502 after login: "the terminal is not answering (ttyd still starting or stopped)"

The gateway let you in, but ttyd, which runs the browser's panel, does not answer. Right after `remote on` it may still
be starting; otherwise it stopped, and `iroost remote status` says "ttyd: stopped (iroost remote off, then on)".

**Fix:** reload once. Still there: `iroost remote off`, then `iroost remote on`.

### The URL does not open at all

The remote is off (it expires after `IROOST_REMOTE_TTL`, 8 hours by default), the URL is an old one (every `remote on`
makes a new one), or the device is not on your tailnet. While the remote turns itself off you get an alert:
"expired, turned off", "the gateway stopped; turned off", "tailscale serve ended; turned off" (Tailscale was quit or
disconnected).

**Fix:** `iroost remote status` on the computer; turn it on again if it is off. On the other device, check that
Tailscale is connected.

### `could not unpublish …`, or `remote: off, but its path may still be published`

Everything was stopped, but Tailscale could not confirm the URL's path is gone (Tailscale quit, `tailscaled` down, the
operator permission removed), so the session file, the only record of that path, was kept. `doctor` says it as "a path
may still be published". `remote on` refuses until it is cleaned: "remote on: the last remote is still published".
Nothing answers on that path while the gateway is stopped.

A second cause, on macOS: the app installs `/usr/local/bin/tailscale` as a `#!/bin/sh` wrapper that does not `exec` the
real client, so signals to a serve started through it never reached the client, and `tailscaled` kept its foreground
route for good (`tailscale serve --set-path … off` answers "handler does not exist": it only knows the background
config). The panel now uses the app's own binary and ends serve with SIGINT; if a route of an older version is still
there, `remote off` runs `tailscale serve reset`, but only when that route is the only thing served.

**Fix:** update the panel, then `iroost remote off`. If it still says so (Tailscale not running, or other serves
of yours on the machine), start Tailscale and run it again. By hand: `tailscale serve status --json` lists what is
published (the plain `tailscale serve status` can say "No serve config" while a path is published), and
`tailscale serve --https=443 --set-path /<uuid> off` removes a background one, and `tailscale serve reset` any (it
also drops your other serves).

### `w` in a browser has no rotate or turn off ("not from a browser's panel: …")

By design: a browser's own panel offers only the two copies and who is connected, so a browser never turns off or
logs out the remote it is using.

**Fix:** on the computer, press `w` in its panel, or run `iroost remote rotate` or `iroost remote off`.

### `rotate failed: …; remote is off`, or `it expires in under a minute`

A rotate starts a new gateway; when it cannot start, the remote is turned off rather than left half on. In its last
minute, a remote is not rotated.

**Fix:** read the reason after "rotate failed:", then `iroost remote on`.

### `another iroost remote command is still running after 30 s (or … cannot be locked)`

`remote on`, `off` and `rotate`, and the check every other remote command makes first, run one at a time (a lock in
`~/.cache/iroost/remote/lock`), so a `status` or a second panel's `w` during a rotate waits for it instead of
taking the old, stopped gateway for a dead remote. This one waited 30 s, though a `remote on` or `rotate` holds the
lock for seconds (never during the allowlist prompt): another remote command is stuck, likely waiting on Tailscale.

**Fix:** finish or Ctrl-C the other command, then try again. The lock ends with the process that holds it; the file
itself can stay.

### A copy in the browser does not reach its clipboard ("Copied text ready — click to copy")

Safari lets a page write the clipboard only right after a click, so the copy waits in that note for 15 seconds.

**Fix:** click the note. Copies made in a browser's panel go to that browser's clipboard, not to this computer's (a
session on this computer is the exception: its copies land on both). More in
[remote.md, copy](remote.md#copy-select-and-the-right-button).

---

## Pokémon

### I see text tags but no sprites

Sprites are the default, and the panel falls back to text tags when the terminal cannot display real images (such as
macOS `Terminal.app` or inside `tmux`), or when `curl` and ImageMagick are missing. Check that the footer's `[≡ menu]`
is not on text or off, and that `IROOST_POKEMON` is not set to something else in your shell. **Fix:** open the panel in
**Ghostty** (or **kitty**, outside tmux) for real PNG sprites, and run `iroost doctor` to check that `curl` and
ImageMagick (`magick`) are installed.

### The sprites are blocky, or blurry in macOS Terminal while clear in Ghostty

In Ghostty (and kitty, outside tmux), the panel sends a crisp 240×144 PNG for each card using the Kitty graphics
protocol (`term.png`). macOS Terminal (`Terminal.app`) does not support the Kitty graphics protocol (nor inline terminal
images) and runs the panel inside `tmux`, where 3 text rows only allow a 10×6 half-block approximation (`term.ans`). The
panel falls back to clean **text tags** (`#025 pikachu` + `!` / `✓` / `zZz` mood) in terminals that cannot display
real PNG images.

**Fix:** open the panel in **Ghostty** (outside tmux) for full-resolution PNG sprites; in **macOS Terminal**, clean text
tags show automatically (or set `IROOST_POKEMON_IMAGES=halfblocks` in `~/.zshenv` if you specifically want half blocks).

### A Pokémon stays a Poké Ball

Its art is not cut yet: the panel cuts at most three per refresh, in the background. A failed download (no network,
GitHub unreachable) is tried again after a minute. **Fix:** wait a refresh or two; `r` refreshes now. Still a ball after
a few minutes: run `iroost _art 25` (the Pokémon's number) and read what it prints, or `iroost doctor`.

### There is no strip in the browser

It needs the remote to be on **and** to know the state directory, which a gateway started before this feature does not.
**Fix:** `iroost remote off`, then `remote on` again (it rebuilds the gateway). Then check that sessions exist
(`~/.cache/iroost/web-sessions.json` appears after the panel's next refresh while the remote is on) and that the
page was reloaded.

### Clicking a Pokémon does nothing in the browser

The click names the panel by the `id=N` in its terminal title, which the panel sets when the browser attaches. **Fix:**
reload the page. If the layout was started before this feature, quit the panel in the browser (`q`) and reload. Not
working in a very wide window with `IROOST_NARROW=0`: that setting turns the title hooks off.

## Starting over

```sh
./install.sh --uninstall   # removes the command, shell hook, Claude skill and Ghostty key (keeps profiles)
./install.sh               # installs everything again
```

Your profiles stay in `~/.config/iroost/profiles/`. Remove one with `iroost profile remove NAME`.

### Two sessions in the same folder

Right-click a session and pick **another Opus / Sonnet / Agy / opencode session in this folder**, or **new terminal in
this folder (no agent)**. A name already in use becomes `NAME-2`, `NAME-3`..., and `NAME-N` opens in NAME's folder,
so each one is its own tmux session. A terminal row shows `shell` and is always idle (`·`): the panel cannot read
what runs in it. `iroost start PROFILE term NAME` does the same from a shell (`IROOST_DIR=/folder` picks the folder).

### The Spotify block (now playing) is missing

It sits above `[≡ menu]` and shows only when the **Spotify desktop app** (macOS) is running, signed in and has a track
loaded or playing: a signed-out or idle app has none, so nothing is shown. Nothing to turn on; `IROOST_SPOTIFY=off` in your
shell hides it.

- **Never shows.** Start Spotify and play something. The panel never starts Spotify itself. The first time, macOS may
  ask to let your terminal control Spotify (System Settings → Privacy & Security → Automation): allow it.
- **No cover.** It needs the network (the panel downloads the cover) and a panel wide enough (about 40 columns);
  otherwise the block is the 3-line version (title, bar, buttons).
- **Clicks.** ⏮ ⏸/▶ ⏭ act on Spotify; a click on the bar seeks. It follows Spotify within 2 seconds.

### The pull request list disappears after ↻ refresh

The refresh button fetches the list again from GitHub. It used to delete the saved list first, so one failed fetch
(offline, GitHub rate limit, a stale `GITHUB_TOKEN`) left the section empty. Now the last list stays on screen until
GitHub answers with a new one. If it stays old, run `iroost doctor`: it shows which GitHub account the panel uses.

### The panel freezes, or the machine's load climbs after a few panels

Older versions had three ways to freeze it: a panel closed from its tmux layout never ended (its `_panel`, `_quit` and
`_spotpoll` stayed alive, each asking Spotify for the track every 2 seconds, with no limit on the wait), a Spotify that
did not answer piled up `osascript` calls, and a refresh waited for the slowest machine and for GitHub. Now a quitting
panel flags its pollers to stop, Spotify gets 3 seconds, a machine 8, each machine's sessions show as soon as it
answers, the pull requests refresh on their own (only a panel with no list yet waits for its first one), and
`iroost open` ends panels a dead layout left.

**Fix:** update the panel (`git pull`) and run `iroost open`: it ends the old ones. By hand:
`ps -axo pid,ppid,command | grep 'iroost _'` shows them, and a `_panel` whose parent (`ppid`) is `1` is dead (on
Linux the parent can be your `systemd --user` instead, which takes in orphans there; older versions missed those):
`kill -9` it. `pkill -f 'iroost _spotpoll'` ends the Spotify pollers.

### A machine's heading says `not answering`

Its machine did not answer the last refresh (down, asleep, a slow SSH or a tmux server that refuses you). The rows it
sent last stay and raise no alerts; a profile that never answered has a heading with no rows. The other machines do
not wait for it: their rows keep updating, and a slow machine's rows arrive when it answers. The panel's 15-second
clock asks it again about 15 seconds after it last asked (after an ask of your own, that can be up to 30 seconds),
and `r` asks it now; check it with `iroost profile test PROFILE`. A machine whose tmux server is simply
not running answers "no sessions": its heading says `online` and it shows no rows.

The two profiles of one host share one SSH connection. If that connection stalls, it closes itself after about 15
seconds of silence, and the next command makes a new one.
