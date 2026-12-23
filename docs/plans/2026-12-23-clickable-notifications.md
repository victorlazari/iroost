# Clickable notifications: a click opens iroost on the session that asked

One developer, one pull request. Tasks are ordered; each names its files, its functions and its tests.
[AGENTS.md](../../AGENTS.md) is binding, above all the test isolation rule and "nothing installed without a yes".

## The problem

`internal/notify/notify.go` shows a macOS notification by piping `display notification` to `osascript`, so macOS
attributes it to Script Editor and a click opens Script Editor. With `terminal-notifier` on PATH it passes `-group`
only, so a click does nothing useful. Nothing outside a panel can tell it to show a session.

## The design

**1. iroost gets a small app of its own, made on the person's computer.** `osacompile` compiles an AppleScript
(embedded in the program) into `CONFIG/notifier/iroost.app`; `plutil` gives it a bundle identifier
(`io.github.victorlazari.iroost`), the name `iroost`, the icon and `LSUIElement` (no Dock icon); `codesign --force
--sign -` seals it. All four tools ship with macOS (`/usr/bin`), so nothing is downloaded or installed with brew, and
the release stays four Go binaries built on Linux.

**2. The app posts and receives.** iroost runs `iroost.app/Contents/MacOS/applet post` with one JSON object on stdin
(title, subtitle, body, id, and a `click` of `argv` and `env`). The app delivers an `NSUserNotification` whose
`userInfo` is that `click`, and quits. A click on the notification starts the app again (macOS does, by bundle
identifier); its delegate reads the clicked notification's own `userInfo` and runs that `argv` with `NSTask`. So each
notification on screen carries its own session, however many there are.

**3. The click runs `iroost _clicked PROFILE SESSION`.** It records that a click works here (a marker file), then
calls `_goto`, which picks the open panel, brings the terminal app forward with `open -a`, marks the session read,
points the viewer at it through the state files a click on a row already uses (`viewer.Point`), has the panel's
highlight follow (`ID.follow`, which panels already poll every second), and leaves a request file (`ID.goto`). The
panel takes the request on its next poll and runs `_raise` itself: the exact window, tab and split to the front, and
the keyboard into the viewer only once the viewer cannot be showing another session.

**4. Opt in, proven by a click.** The app is made only by `iroost doctor --fix`, after a screen that lists the
commands and a yes. Alerts go through the app only once a click on its test notification has been seen
(`CONFIG/notifier/clicked`). Until then they keep today's route. The spike showed why: macOS asks once whether the
new app may show notifications, and until the person answers, its notifications are stored and never shown.

### Why this one

| Option | Verdict |
|---|---|
| **App made by `osacompile` (chosen)** | Own name and icon; the payload rides on each notification; no install, no release change; works when iroost is closed (the click then says so). Cost: a deprecated API (`NSUserNotification`), one macOS permission question, an ad-hoc signature. |
| Prebuilt Swift helper in the release | The modern API (`UNUserNotificationCenter`), but the release is built on Linux (`release.yml`): it would need a macOS job, a universal binary, and real signing to be trusted. Too much for one PR. Compiling Swift on the person's Mac needs the Command Line Tools, which not everyone has. |
| `terminal-notifier -execute` | Needs `brew install`, so not out of the box; `-execute` takes a shell command line, so every session name would have to be shell-quoted. Left as it is today when the app is not in use. |
| Ghostty OSC 9 / 777 | The click focuses the surface that sent it and carries no session; Ghostty only, not through tmux; the panel's terminal has one writer (Bubble Tea). |
| Plain `display notification` from an applet | A click opens the applet but tells it nothing: with two notifications on screen it cannot know which was clicked. |
| The click handler does everything itself | It would send Apple events to Ghostty from the app (`focus`), which macOS gates behind a second permission ("iroost wants to control Ghostty"), lost again whenever the app is rebuilt. So only the panel, which already scripts Ghostty from inside it, sends them. |

### Security

Session names, profiles and screen text come from other machines and are untrusted. They are only ever: JSON string
values on the app's stdin (encoded by `encoding/json`), `NSString`s inside the notification, and separate elements of
an `argv` handed to `NSTask`. Nothing is put into AppleScript source, a shell line or a `do shell script`. The
AppleScript source is a constant. `_goto` refuses a profile that is not one path element, reads only
`raw-PROFILE`, and compares the session name with the names listed there before using it. `open -a` gets an app name
from a fixed table, never file contents. The app runs whatever `argv` a notification of its own bundle carries; only a
process already running as the person can post one, and that process could run the command itself.

### Environment of a click

The app is started by launchd: `PATH=/usr/bin:/bin:/usr/sbin:/sbin`, no `IROOST_*`. So `click.argv[0]` is the absolute
path of iroost (`e.Self`), and `click.env` carries `IROOST_CONFIG` (`e.Paths.Config`), `XDG_CACHE_HOME`
(`filepath.Dir(e.Paths.State)`) and `IROOST_TMUX_SOCKET` when set. `main()` already adds Homebrew's directories to
PATH (`machine.Extend`), and scripts sent to a machine add them themselves (`withPath`), so tmux is found. `HOME` and
`SSH_AUTH_SOCK` come from launchd; SSH profiles ride the shared connection the panel keeps open.

### What a click does, case by case

| Case | Result |
|---|---|
| One panel open, session listed | viewer shows it, highlight moves, mark cleared, window forward, keyboard in the viewer |
| Several panels | the one already showing the session, else the one opened last; a browser's panel and a dead panel's files are never chosen |
| The session ended meanwhile | the panel comes forward; nothing is selected |
| The "N more" notification | the panel comes forward, keyboard in the list |
| No panel open | one notification: "iroost is not open" (no window is opened for the person) |
| A panel from before this change is still running | session shown, highlight moves, terminal app forward; the exact tab and the keyboard need a panel started by the new program |
| Terminal.app (tmux layout) | its window and tab are brought forward by tty; other terminals: the app only, when its name is known |
| Linux | `iroost _goto PROFILE SESSION` works (viewer, highlight, keyboard); no click action on `notify-send` (see Out of scope) |

## Spike evidence (macOS 27.3, arm64, Ghostty 1.4.0, 2026-12-23)

Done in `/tmp/iroost-spike.*` with an app named "iroost spike" (`io.github.victorlazari.iroost.spike`).

**Observed**

- `NSUserNotificationCenter` and `NSUserNotification` still exist on macOS 27.
- `osacompile -s -o X.app` reads the source from stdin and makes a universal, ad-hoc signed applet. It has no
  `CFBundleIdentifier`; `plutil -replace` adds one (it inserts a missing key). Editing `Info.plist` or `Resources`
  breaks the seal (`a sealed resource is missing or invalid`) until `codesign --force --sign -` runs again.
- Run directly (`Contents/MacOS/applet post`, never `open`), the app sees its arguments and stdin, is attributed to
  its own bundle (`usernoted: Connection io.github.victorlazari.iroost.spike`, `app name: iroost spike`) and is
  registered with LaunchServices by that run.
- Delivery works: the delegate's `didDeliverNotification` fired and `deliveredNotifications` listed the note. A second
  post with the same `identifier` replaced the first; another identifier added one. A post takes about 1.3 s.
- **Permission:** the first post made macOS show its own alert asking whether the app may send notifications. Until it
  was answered, every notification was stored with `alertStyle: none` and not shown. After the person chose Allow
  (`Authorization set ... allow: YES`), posts were presented as banners. The permission survived a rebuild of the app
  under the same identifier and path.
- Hostile text (quotes, `$(id)`, backticks, a leading `-`, non-ASCII) arrived unchanged as JSON values. Click payloads
  of 600, 900, 1500 and 6000 bytes were all delivered (the documented 1 KB limit did not stop them here).
- Started as a click starts it (LaunchServices, launchd's environment, no arguments), the app runs, waits, and
  quits by itself.
- A custom `.icns` in `Resources`, with `CFBundleIconFile` naming it and `CFBundleIconName` and `Assets.car`
  removed, is the icon macOS resolves for the app (`NSWorkspace iconForFile`, rendered and looked at).
- Ghostty's dictionary documents `focus` as "Focus a terminal, bringing its window to the front"; the panel process
  on this machine is `login ... -c exec -l .../iroost _panel ID`, so its ID is read from the end of the command line.

**Proven with the finished program (same Mac, same day)**

- A click reaches `didActivateNotification` with the notification's `userInfo`, in an app macOS has just started: a
  click on the test wrote the `clicked` mark.
- A click on an alert moved the viewer from a session of one profile to a session of another, with Ghostty in front.

**Not proven yet**

1. That a second alert of the same session, the first left unclicked, shows a new banner (the app removes the first).
2. The Terminal.app script, and a click with the viewer closed, on a real desktop.

## The app's source

`internal/notify/applet.applescript`, as spiked. `line` and `center` are reserved words in AppleScript: do not rename
variables back to them.

```applescript
use AppleScript version "2.4"
use framework "Foundation"
use framework "AppKit"
use scripting additions

property idles : 0

on run
	set nc to current application's NSUserNotificationCenter's defaultUserNotificationCenter()
	nc's setDelegate:me
	set args to (current application's NSProcessInfo's processInfo()'s arguments()) as list
	if (count of args) < 2 or item 2 of args is not "post" then return
	set input to current application's NSFileHandle's fileHandleWithStandardInput()'s readDataToEndOfFile()
	set req to current application's NSJSONSerialization's JSONObjectWithData:input options:0 |error|:(missing value)
	if req is missing value then
		set idles to 99
		return
	end if
	set n to current application's NSUserNotification's alloc()'s init()
	n's setTitle:(req's objectForKey:"title")
	n's setSubtitle:(req's objectForKey:"subtitle")
	n's setInformativeText:(req's objectForKey:"body")
	n's setIdentifier:(req's objectForKey:"id")
	set click to req's objectForKey:"click"
	if click is not missing value then n's setUserInfo:click
	nc's deliverNotification:n
end run

on idle
	set idles to idles + 1
	if idles ≥ 5 then quit
	return 1
end idle

on userNotificationCenter:nc shouldPresentNotification:n
	return true
end userNotificationCenter:shouldPresentNotification:

on userNotificationCenter:nc didDeliverNotification:n
	set idles to 99
	quit
end userNotificationCenter:didDeliverNotification:

on userNotificationCenter:nc didActivateNotification:n
	set click to n's userInfo()
	nc's removeDeliveredNotification:n
	if click is not missing value then
		set argv to click's objectForKey:"argv"
		if argv is not missing value and (argv's |count|()) > 0 then
			set env to current application's NSMutableDictionary's dictionaryWithDictionary:(current application's NSProcessInfo's processInfo()'s environment())
			set extra to click's objectForKey:"env"
			if extra is not missing value then env's addEntriesFromDictionary:extra
			set t to current application's NSTask's alloc()'s init()
			t's setLaunchPath:(argv's objectAtIndex:0)
			t's setArguments:(argv's subarrayWithRange:{location:1, |length|:((argv's |count|()) - 1)})
			t's setEnvironment:env
			try
				t's |launch|()
			end try
		end if
	end if
	set idles to 99
	quit
end userNotificationCenter:didActivateNotification:
```

The JSON contract (`title`, `subtitle`, `body`, `id`, `click.argv`, `click.env`) is what an app built by an older
iroost still reads: add keys, never rename them.

## Before starting

- **The icon files come from the coordinator**, before Task 2: `docs/icon/iroost.svg` (master),
  `docs/icon/iroost-1024.png`, `internal/notify/iroost.icns` and `internal/notify/iroost.png` (128 px, for Linux). The
  `.icns` lives in `internal/notify` because `go:embed` cannot reach outside its package. Do not draw a placeholder.
  To remake the two derived files from the PNG:
  ```sh
  mkdir iroost.iconset
  for s in 16 32 128 256 512; do
    sips -z $s $s docs/icon/iroost-1024.png --out iroost.iconset/icon_${s}x${s}.png
    sips -z $((s*2)) $((s*2)) docs/icon/iroost-1024.png --out iroost.iconset/icon_${s}x${s}@2x.png
  done
  iconutil -c icns iroost.iconset -o internal/notify/iroost.icns && rm -r iroost.iconset
  sips -z 128 128 docs/icon/iroost-1024.png --out internal/notify/iroost.png
  ```
- Never run the program against a person's `~/.cache/iroost`, `~/.config/iroost` or tmux; every test has its own.

## Tasks

### Task 1 · `_goto` and `_raise`: an open panel shows a session (`internal/layout`)

No notifier involved: this task is testable on its own and useful on Linux.

**Files:** `internal/layout/goto.go` (new), `goto_test.go` (new), `verbs.go`, `procs.go`, `rules.go`, `box.go`,
`open.go`, `fake_test.go`, `verbs_test.go`; `internal/viewer/viewer.go`, `viewer_test.go`.

```go
// verbs.go: two more verbs (TestTheVerbsAreTheLayouts: 16)
"_goto": on((*box).goTo), "_raise": on((*box).raise),

// box.go: one more hand; system(): exec.Command("open", "-a", app).Run()
front func(app string) // bring a Mac app forward

// procs.go: sweep's loop, shared. IDs are digits only (^[0-9]+$): they name files.
func (b *box) running() map[string]bool // the IDs of the panels a process runs: a command line ending " _panel ID"

// goto.go
const noPanel = 2 // _goto's exit code when no panel is open here

// goTo is a click on a notification. args: PROFILE SESSION, or none (the panel only comes forward).
func (b *box) goTo(args []string) int
// panelFor is the open panel that takes a click: it runs, has ID.mode, is not a browser's (no ID.remote). The one
// whose ID.target is key wins, else the one whose ID.mode is newest. Empty: none.
func (b *box) panelFor(key string) string
// listed reports whether prof's last rows (raw-PROFILE) hold session. prof must be one path element.
func (b *box) listed(prof, session string) bool
// raise is the panel's answer to ID.goto: its window, tab and split to the front. args: ID, then "viewer" when the
// keyboard goes to the viewer; without it, to the panel.
func (b *box) raise(args []string) int

// rules.go
func appOf(mode, term string) string        // the Mac app to bring forward; "" when not known
func raiseTerminalWindow(tty string) string // the AppleScript for Terminal.app
```

`goTo`, in order:

1. `key` is `args[0]+"/"+args[1]` when there are two words, `args[0]` is one path element (not empty, `.`, `..`,
   no `/`) and `viewer.SplitKey(key)` says ok; else empty.
2. `id := b.panelFor(key)`; empty: return `noPanel`.
3. On a Mac, `b.front(appOf(b.mode(id), b.read(id, "term")))` when the name is not empty. It comes first: nothing
   that asks a machine delays it.
4. Write `ID.click`, this click's own mark (the later click wins).
5. When `key != ""` and `b.listed(prof, session)`: `alert.Store{Dir: b.e.Paths.State}.Read(prof, session)`, point
   the viewer (`b.point(id, key, false)`, which writes `ID.target` at once and returns the machine work), write
   `ID.follow` = key. `_goto` never respawns a closed viewer (no Ghostty Apple events from the click); `raise` does.
6. Write `ID.goto`, through a temporary file and a rename (the panel must never read half of it):
   - `viewer` at once when the viewer is closed, or `ID.target` and `ID.target.on` were both already the key;
   - else empty (the panel comes forward, keyboard in the list), also when nothing was selected.
7. In the second case, do the machine work, then wait for `ID.target.on` = key and write `ID.goto` = `viewer`,
   only while `ID.target` is still the key, `ID.click` is still this click's, and under 3 seconds have passed since
   the click. The limit is the keyboard's alone: the switch runs to its end, however long it takes.

A switch is not run when a later pick has changed `ID.target`. It empties `ID.target.on` first, and writes it only
when the machine says `switched` and `ID.target` is still the key: a failed or lost switch leaves the keyboard in
the list. Switches do not wait for one another; two that overlap and finish out of order are accepted.

`appOf`: mode `ghostty` → `Ghostty`; mode `tmux`: `Apple_Terminal` → `Terminal`, `iTerm.app` → `iTerm`,
`ghostty` → `Ghostty`, `WezTerm` → `WezTerm`; anything else → empty.

`raise`: mode not `tmux` (Ghostty): `b.ghostty("activate\nfocus (terminal id \"" + quoted(me) + "\")")`. Mode `tmux`
on a Mac with `ID.term` = `Apple_Terminal`: the first `#{client_tty}` of `iroost-ID` (as `quit` reads it), then
`b.osascript(raiseTerminalWindow(tty))`. Then `viewer`: respawn the viewer when the `ID.vpid` process does not run,
and `b.focus([]string{id})`; otherwise, in a tmux layout,
`b.toPanel(id)` and `select-pane -t ME`.

```applescript
tell application "Terminal"
  repeat with w in windows
    repeat with t in tabs of w
      if tty of t is "TTY" then
        set selected of t to true
        set frontmost of w to true
      end if
    end repeat
  end repeat
  activate
end tell
```

`TTY` goes through `quoted()`, as in `closeTerminalWindow`.

`viewer.go`: `func (f Files) TakeGoto(now time.Time) (where string, ok bool)` reads and removes `ID.goto`; a file
older than 10 seconds is removed and not ok (a panel that was frozen must not take the keyboard late).
`open.go`: add `"goto"` to the files `open` removes for a reused ID.

**Tests** (`fake(t)`: temporary state, recorded tmux and AppleScript, no real process):

- two words select, mark read (an `unread/P/S` file is gone), write `ID.target`, `ID.follow`, `ID.goto`, and call
  `front("Ghostty")` on darwin in Ghostty mode;
- a closed viewer, or one already on the session: `viewer` at once; a blocked machine: `ID.goto` stays empty; a quick
  switch ends with `viewer`; a failed, slow or overtaken one does not, and a slow one still completes; a row click
  works while a `_goto` waits; of two quick clicks only the later moves the keyboard;
- no arguments, or a session that `raw-P` does not list: `ID.goto` is empty, no `target`, no `follow`;
- no `_panel` process: exit 2, nothing written; a state file of a dead panel is never chosen; a panel with
  `ID.remote` is never chosen; of two live panels the one whose target is the key wins, else the newest;
- a profile of `..`, `a/b` or empty selects nothing and reads no file outside the state folder;
- `raise` in Ghostty mode sends `activate` and `focus` with the pane ID quoted (an ID holding `"` stays inside the
  string); in Terminal mode the script names the client's tty; `viewer` runs the focus; on Linux no AppleScript;
- `TakeGoto`: fresh, stale, absent; `appOf` table;
- `tests/cli.sh`, beside its `_sweep` case and with the same stand-in (`sh -c 'sleep 20; :' "$P" _panel 43`): with
  `43.mode` = `tmux` and no `43.term` (so no app is brought forward), `"$P" _goto` exits 0 and leaves `43.goto`;
  with the stand-in gone it exits 2. No session is named, so no viewer is touched.

### Task 2 · The app, and posting through it (`internal/notify`)

**Files:** `internal/notify/applet.applescript` (new), `app.go` (new), `app_test.go` (new), `iroost.icns`,
`iroost.png` (from the coordinator), `notify.go`, `notify_test.go`.

```go
// notify.go: Host gets one more hand; the real one returns what the program said when it fails.
Do func(stdin string, argv ...string) error

// app.go
var bundleID = "io.github.victorlazari.iroost" // a var: the real-build test uses another

//go:embed applet.applescript
var appletSource string
//go:embed iroost.icns
var icon []byte

func appDir(e *cli.Env) string    // CONFIG/notifier
func appPath(e *cli.Env) string   // CONFIG/notifier/iroost.app
func appletPath(e *cli.Env) string // .../Contents/MacOS/applet
func stamp() string               // sha256 of appletSource, icon and bundleID, in hex: what this iroost would build
// build makes the app in CONFIG/notifier/new, then moves it into place and writes CONFIG/notifier/built = stamp().
func build(e *cli.Env) error
// state is none (no app), made (never clicked), stale (clicked, built by another iroost) or ready.
func state(e *cli.Env) appState
```

`build`, each step through `host.Do` with fixed words and paths as separate arguments:

1. remove and make `CONFIG/notifier/new`;
2. `osacompile -s -o NEW/iroost.app`, the source on stdin;
3. `MkdirAll` and write `NEW/iroost.app/Contents/Resources/iroost.icns`; remove `Assets.car` and `applet.icns`
   beside it (they would win over the icon);
4. `plutil -replace CFBundleIdentifier -string ID PLIST`, `-replace CFBundleName -string iroost`,
   `-replace LSUIElement -bool true`, `-replace CFBundleIconFile -string iroost`, `-remove CFBundleIconName`;
5. `codesign --force --sign - NEW/iroost.app`, after every change to the bundle;
6. remove the old app, rename the new one into place, remove `new`, write `built`. `clicked` is kept.

Posting. `One` keeps its signature (no click) for callers outside the package; inside:

```go
type note struct {
	title, subtitle, body, group string
	click []string // the words after `iroost _clicked`; nil: a click only dismisses
}
// post shows one notification. trial: use the app as soon as it exists (iroost notify, the fix's test).
func post(e *cli.Env, n note, trial bool)
```

On a Mac, when the app's `applet` is readable and (`clicked` exists or `trial`): marshal
`{"title","subtitle","body","id","click":{"argv":[e.Self,"_clicked",...],"env":{...}}}` and
`host.Run(true, json, appletPath(e), "post")`. When the `click` object alone is over 900 bytes, its words are
dropped (a bare `_clicked`, which only brings the panel forward); one still too big is left out.
Otherwise the two routes of today, unchanged. `alert.show` passes `click: []string{a.profile, a.session}`; the "N
more" note passes an empty, non-nil `click`. Update the package comment: the text reaches a notifier as an argument
or as JSON on its input, never inside a script or a command line.

Linux: write the embedded `iroost.png` to `STATE/notify-icon.png` when it is missing or its size differs, and add
`-i PATH` before `--`. When it cannot be written, no `-i`. The tests' `env()` needs `Paths.State`.

**Tests:**

- fake host, temporary config: `build` runs `osacompile`, five `plutil`, `codesign` in that order, with the source on
  stdin and no session text anywhere; the icon file on disk equals the embedded bytes; `codesign` comes after the
  icon and the plist; `built` holds `stamp()`; a failing step returns its error and leaves the old app in place;
- `iroost.icns` starts with `icns`, its length field equals its size, and it is under 1.5 MB;
- routing: no app → `osascript` as today; app without `clicked` → as today for alerts, the app for `trial`; app with
  `clicked` → one call, `[appletPath, "post"]`, and stdin that unmarshals to the expected title, id
  (`iroost/PROFILE/SESSION`), `click.argv` (`[self, "_clicked", profile, session]`) and `click.env`;
- hostile text (`"`, `\`, a newline, `$(id)`, a leading `-`, non-ASCII) round-trips through the JSON and appears in no
  argument; an over-long session name leaves a bare `_clicked`, never drops the notification;
- "N more": `click.argv` is `[self, "_clicked"]`; `One` (the remote's): no `click` key;
- Linux: `-i` with the icon's path, and none when the state folder cannot be written;
- **real build, darwin only** (`runtime.GOOS == "darwin"`, `osacompile` on PATH, else skip): with `bundleID` set to
  `io.github.victorlazari.iroost.test` and the real `Do`, `build` into `t.TempDir()`; then the icon in the bundle
  equals the embedded bytes, `plutil -extract CFBundleIconFile raw` says `iroost`, `LSUIElement` is true, and
  `codesign --verify --strict` passes. The test never starts the app and never calls `lsregister`.

### Task 3 · `_clicked`, the doctor's line and its fix (`internal/notify`, `cmd/iroost`)

**Files:** `internal/notify/notify.go`, `app.go`, `notify_test.go`, `app_test.go`; `cmd/iroost/main.go`,
`main_test.go`, `help.txt`.

```go
// Verbs are `iroost notify`, the panel's `iroost _notify RECORD...` and the app's `iroost _clicked [PROFILE SESSION]`.
// goTo is the layout's `_goto`.
func Verbs(goTo cli.Verb) map[string]cli.Verb
// clicked is a click on a notification: it proves clicks work here, then asks the open panel for the session.
func clicked(e *cli.Env, goTo cli.Verb, args []string) int
func fix(e *cli.Env, what string) *check.Fix
```

`main.go`: `notify.Verbs(lv["_goto"])`, as `setup.Verbs` is handed `lv["open"]`.

`clicked`: when the app exists, write `CONFIG/notifier/clicked`. One argument `--test`: post "Clickable
notifications are on" (no click) and return. Otherwise `code := goTo(e, args)`; when it is 2, post title `iroost is
not open`, body `Run iroost open to see SESSION (PROFILE)` (or `Run iroost open` without a session), group
`iroost-closed`. Two arguments are always a profile and a session, so a profile named `--test` is not the test.

`iroost notify` posts its sample with `trial` and `click: []string{"--test"}` (its session is made up, so there is
nothing to open): it is the way to send the test again, and a click on it confirms.

The doctor's notification line on a Mac (`notifierLine` takes the env; other systems as today):

| State | Line | Fix |
|---|---|---|
| no app, no terminal-notifier | `·` `notifications: osascript (a click opens Script Editor)` → `iroost doctor --fix makes a click open the session` | make it |
| no app, terminal-notifier | `·` `notifications: terminal-notifier (a click does nothing)` → same hint | make it |
| made, not clicked | `·` `notifications: iroost.app is made, not clicked yet` → `iroost notify sends a test: allow it when macOS asks, then click it` | none |
| clicked, `built` ≠ `stamp()` | `·` `notifications: iroost.app is from another iroost` → `iroost doctor --fix updates it` | update it |
| ready | `✓` `notifications: iroost.app (a click opens the session)` | none |

The fix: `What: "make a click on a notification open its session"` (or `"update the notification app"`),
`Changes: false`, and `Shows` lists exactly: the `osacompile` line with the app's path, one line for the five
`plutil` changes naming the identifier, the `codesign` line, the `lsregister -f` line, and `then one test
notification: macOS asks once whether iroost may show notifications`. `Do`: `build`; `lsregister -f APP`
(`/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister`, its
failure ignored); post the test with `trial` and `click: []string{"--test"}`; print two lines: choose Allow when macOS
asks, then click the notification named "iroost: click me".

**Tests:** `clicked` writes the marker only when the app exists; `--test` posts the confirmation and does not call
`goTo`; exit 2 posts "iroost is not open" naming the session; exit 0 posts nothing; `goTo` receives the arguments
unchanged. The five doctor lines, each with or without a fix. The fix's `Shows` holds every program `Do` runs
(compare the first word of each recorded call with the lines). `TestTheVerbs` and `cmd/iroost`'s verb tests know
`_clicked`.

### Task 4 · The panel answers the request (`internal/panel`, `internal/legacy`)

**Files:** `internal/panel/world.go`, `model.go`, `harness_test.go`, `panel_test.go`; `internal/legacy/legacy.go`,
`legacy_test.go`.

```go
// world.go, in World
Raise() (viewer, ok bool) // a click on a notification asked this panel to come forward, once; viewer: with the keyboard in the viewer

// legacy.go
func (b *Bridge) Raise() (bool, bool) // b.files.TakeGoto(b.Now()); viewer is where == "viewer"

// model.go
pollMsg struct { follow string; locked, raise, raiseViewer bool }
```

`poll` fills the two fields from `w.Raise()`. `polled`: the follow branch as today; then, when `raise`, one more
command: `w.Quiet("_raise", id)` or `w.Quiet("_raise", id, "viewer")`. Nothing is drawn, so the rule that only
`internal/render` writes to the terminal holds.

A sessions list that is capped and scrolled (`layout.SessMax`) does not list every session, and `want` then waits
for a row that never comes. In the follow branch, before `rebuild`, move `m.sessScroll` so the followed session is
inside the window (count sessions across `m.rows()` in order; `render`'s `window` shows those numbered
`sessScroll+1` to `sessScroll+SessMax`). If this turns out larger than a few lines, leave it out and say so in the PR.

**Tests** (the harness's `fakeWorld` gets `raise`, `raiseViewer`): a tick with a request runs
`_raise ID viewer` once and not again on the next tick; without `viewer`, `_raise ID`; with `follow` in the same
tick the highlight moves too; a followed session scrolled out of a capped list is highlighted. `legacy`: `Raise`
takes the file once, ignores a stale one.

### Task 5 · Words (`README.md`, `docs/troubleshooting.md`, `AGENTS.md`, `cmd/iroost/help.txt`)

- README: the icon above the banner (`<img src="docs/icon/iroost.svg" width="96" alt="iroost">`); the "Told when
  it's your turn" row says a click opens the session once `iroost doctor --fix` has made the app; "Inside the
  repository" names `docs/icon/` and the app in `notify`; drop `brew install terminal-notifier` as advice.
- Troubleshooting, under Alerts, each with its fix: a click opens Script Editor; no notification after making the app
  (System Settings → Notifications → iroost, Focus; `iroost notify`); the app is made but alerts still come from
  Script Editor (click the test once); a click brings the terminal forward but not the session's tab (a panel from
  before the update: `q`, then `iroost open`); "iroost is not open"; the old icon still shows (log out and in);
  removing it (delete `~/.config/iroost/notifier`). Replace the "No notification on macOS" text that names Script
  Editor as the only source.
- AGENTS.md, one bullet: the notification app is `internal/notify/applet.applescript`, built by `iroost doctor
  --fix` only; it reads one JSON object on stdin and runs only the `argv` a notification carries; session text never
  becomes script text; changing the script or the icon changes `stamp()` and the doctor offers the rebuild.
- `help.txt`: the `iroost notify` line says a click on it opens iroost once the app is made.

### Task 6 · Updating a computer that has a panel open

- Replace the program with a rename, never by copying over it: macOS ends a running program whose signed file is
  rewritten. No tmux server or session has to end.
- An open panel keeps the old program in memory. A click then shows the session, moves the highlight and brings the
  terminal app forward; the exact tab and the keyboard need the panel reopened: `q`, then `iroost open`.
- Reopen from a plain Ghostty tab. Inside tmux or in another terminal, `iroost open` ends iroost's own unattached
  layouts (`clearOld`), never a work session.

## Out of scope

- **A click action on Linux.** `notify-send --action` implies `--wait`: one process per notification stays until the
  notification is closed, and servers differ in whether they ever report it. Not cheap and not sound. `_goto` works on
  Linux for anyone who wires it to their own notifier.
- **A setup screen.** The setup's rule (one screen, a yes, a golden file for each) would mean a new page and new
  golden files for every path through step 8. `iroost doctor --fix` is the compliant route in this PR.
- **Opening a window when no panel is open**, and **`terminal-notifier -execute`**.
- **The remote's alerts.** `remote.Notify` is a no-op that nothing in `cmd/iroost` replaces, although its comment
  says the command wires it: the remote's alerts show nothing today. Found while reading; not fixed here.

## Verification

```sh
go vet ./... && go test -race ./...
/bin/bash -n install.sh && for f in bin/iroost scripts/*.sh; do sh -n "$f"; done
sh tests/cli.sh && sh tests/collector.sh && sh tests/refresh-state.sh && sh tests/freeze.sh
python3 tests/panel-go.py
go test -race -run 'Goto|Raise|Panel' ./internal/layout ./internal/viewer
go test -race -run 'App|Click|Doctor|Build' ./internal/notify
```

## Acceptance

By test:

- every test above passes on Linux and macOS, with no test starting the app, touching the default tmux server, the
  socket named `iroost`, or a real home;
- no session name, profile or text is ever part of an AppleScript source, a shell line or a program's options;
- with no app, or an app never clicked, `_notify` runs exactly what it runs today.

By a person, on a Mac, after `iroost doctor --fix`:

1. The doctor shows the commands and asks; after yes, macOS asks whether iroost may show notifications; the test
   notification is named iroost and shows iroost's icon.
2. Clicking the test shows "Clickable notifications are on", and `iroost doctor` then says `✓ notifications:
   iroost.app`.
3. With Ghostty behind another app and two sessions alerting, clicking the **older** notification brings Ghostty
   forward on the panel's tab, with that session in the viewer, highlighted, its `✱` gone and the keyboard in it.
4. Clicking "N more" brings the panel forward with the keyboard in the list.
5. After ending a session, clicking its notification brings the panel forward and selects nothing.
6. After `q`, clicking a notification shows "iroost is not open".
7. Script Editor never opens.
8. In Terminal.app (`iroost open` there uses the tmux layout), a click brings that window and tab forward. Check
   this on a computer where ending iroost's own layout sessions is acceptable.

## Risks

- `NSUserNotification` is deprecated; it works on macOS 27.3, and a later macOS may remove it. The doctor's line and
  the old route are the way back.
- A person who answers "Don't Allow", or revokes it later, gets no notification from the app; the tone and the `✱`
  remain, and troubleshooting says where to look. iroost cannot read the permission.
- The ad-hoc signature: fine for an app made on the same computer; it would not survive being copied to another.
- A panel started before the update gives the reduced behaviour until it is reopened.
