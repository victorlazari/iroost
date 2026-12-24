# A machine that does not answer must not hold the panel

Branch `fix/unreachable-ssh`, from `main` at v2.4.0. One developer, one pull request (`fix(...)`: a patch release).

## The report

With SSH profiles whose machine cannot be reached, the panel "got stuck": a click on a local session did not show
it, and the list did not refresh as it should. The setup that shows it: local profiles and two SSH profiles on the
same host and key, so both share one SSH master connection; the panel as a Ghostty split on a Mac.

Constraint kept from earlier work: iroost never kills a tmux server or a session.

## Causes, with evidence

Reproduced on v2.4.0 with a temporary `HOME`, a private tmux server and a stand-in `ssh` first on `PATH` that either
hangs or exits 255. "Read" means confirmed in the code only.

| # | Cause | Evidence |
|---|-------|----------|
| 1 | `machine.Argv` sets `ConnectTimeout=5` and `ControlPersist=10m` but no `ServerAlive*`. A request through an existing master has no time limit, so a master whose link died stalls every command through it, for both profiles. | Read: no `ServerAlive` anywhere in the repository. OpenSSH documents `ConnectTimeout` as the connect phase only. Not reproduced: that needs a real sshd. |
| 2 | `viewer.move` leaves another machine by running `scripts.Detach` **on the old machine**, and `Bridge.Select` gives it `context.Background()`. | Reproduced: SSH session to a local one with a hanging `ssh`: `Select` still blocked after 4 s; `ID.target` already names the local session; the second click decides `Ignore`. The viewer's `ssh -t` child is never ended, so the pane never changes, and `_focus` (run after `Select`) never runs. |
| 3 | `viewerTurn` reads any failure of `has-session` as "the session ended" (`there` is `err == nil`). | Reproduced with `ssh` exiting 255: in 0.6 s the viewer went `srv1/a → srv2/c → loc/x`, writing `ID.follow` at each hop, so the highlight jumps by itself. With a hanging `ssh`, the probe has no time limit at all (`box.run` uses `context.Background()`). |
| 3b | After its attach ends, the viewer asks the machine it is leaving even when the panel already picked another row. | Reproduced: attach to a hanging `ssh` ended by hand, target already local: the viewer sat in `has-session` on the dead machine until that child was ended too. |
| 4 | One refresh at a time, and `track` (alerts, then any queued refresh) waits for the slowest scan: `ScanTimeout` 8 s. | Read. Partly refuted: two profiles of one host are scanned in parallel, so the wait is 8 s, not 16 s. It is paid on the first failure and at every retry (once a minute). |
| 4b | `r` does not retry a machine that is down: `scan` honours `Board.Due` for every kind of refresh. | Read: `panel_test.go` asserts it ("asked again only once a minute"), while `docs/troubleshooting.md` promises "or now with `r`". |
| 5 | A switch in place that does not print `switched` leaves `ID.target` on the new session and the pane on the old one; a second click is ignored (`Target == key`). | Reproduced, local to local, with a wrong tty in `~/.cache/iroost-viewer/ID`: `target=loc/y`, `target.on=""`, the machine asked once, the second click not at all. The same happens when the click lands between two viewer turns. |
| 5b | "v2.4.0 made local clicks worse by emptying `ID.target.on`." | Refuted. Before v2.4.0 `.on` kept the old key; `Decide` ignored the second click the same way and the viewer loop behaved the same. The emptying only keeps the keyboard out of a pane on another session, which stays. |
| 6 | Other commands on a machine. | Read. None runs on the event loop. `paint`, rename, end, new session (repositories, free name, started), open repository, interrupt: all `context.Background()`, so on a stalled master the menu's "busy" never ends and a goroutine and an `ssh` are left for ever. Pull requests (10 s limit, `gh`) and `remote` (this computer) are fine. `_goto` goes through `viewer.move`: same as 2. |
| 7 | The list. A down machine's heading reads `NAME ssh · stale · N` in yellow; a machine that never answered has no heading at all. | Read (`render/build.go`, `Board.Rows`). "stale" does not say what is wrong, and a new profile whose machine is down is invisible. |

Checked for the design: ending the viewer's own child from this side (SIGTERM, what `iroost close` already does)
moved a local viewer from session `x` to `y` at once and both sessions were still there.

## Design

**a. Let go from this side.** The panel never asks a machine to let the viewer go. A new verb, `_release ID`, ends
the viewer process's children with SIGTERM: the attach (`sh`/`tmux attach`, or `ssh -t`), or a `has-session` probe.
The viewer loop then reads `ID.target` and attaches it. The tmux session survives an ended client. It is the same
process shape in a Ghostty split, a tmux layout and a browser's layout (the viewer is a pane running
`iroost _viewer ID`). Guard against a reused pid: the process at `ID.vpid` must be this install's `_viewer ID`.
The SSH master is a background process of its own (`ControlPersist`), so ending `ssh -t` never ends the master.

- Another profile: `_release`, nothing sent to the old machine.
- Same profile: switch in place as today, now limited to 10 s; no `switched` and the pick still stands: `_release`,
  and the viewer attaches the pick itself. That is the recovery for cause 5.
- A forced pick (click, enter) of the row that is already the target, when `ID.target.on` is not that row and the
  target was named more than 2 s ago: `Retry`: touch `ID.retry`, then `_release`. The 2 s keep a double-click from
  ending an attach whose switch is still on its way.
- `ID.target.on` keeps its meaning: the key only when the switch said so or the viewer is attaching it. The rule
  that the keyboard never lands in a pane on another session is untouched.

The client left on the far side when the link is dead stays attached there until its sshd notices, and with
`window-size smallest` it can hold that session's size down for other clients. `viewer-attach.sh` therefore lets go
of this panel's previous client on that machine before it attaches, only when the same client process is still
there (tty and pid both match).

**b. No answer is not "ended".** The probe has three answers: there (exit 0), gone (`has-session` exit 1), silent
(anything else: ssh's 255, a signal, the 8 s limit). Silent: the viewer stays on the session, says so, and tries
again after 3 s, then every 10 s; it leaves within 200 ms when another row is picked, tries at once when its row is
clicked again (`ID.retry`), and never writes `ID.follow` or `ID.target`. An attach by `ssh` that exits 255 is
silent without a second question. Once the panel has moved on, the machine left behind is not asked at all.

**c. Stalled connections.** `ServerAliveInterval=5`, `ServerAliveCountMax=3`: a master whose server is silent for
15 s ends itself and the next command makes a new one. A machine that is slow but answers keepalives is never cut.
Masters made by an older iroost have no keepalive, so after a scan that hit its time limit the panel asks the same
machine for `true` (4 s); only if that is silent too does it run `ssh -O exit` on the shared connection. Both
profiles of a host share the master: closing it ends both profiles' clients, which is why it takes two silences.

**d. Refresh.** A round waits at most 2 s for its scans and never for a machine already known not to answer. A scan
that lands later updates its rows, and its sessions are compared for alerts then. A machine is never asked twice at
once. `r` asks every machine now; a down machine is asked again after 14 s instead of a minute (it no longer costs
anyone a wait).

**e. The list.** The heading says `not answering` instead of `stale`, and a profile whose machine was asked and has
never answered gets a heading with no rows.

**f. Menus.** Everything a menu or `paint` runs on a machine gets a 20 s limit; each already reports a failure.

### Rejected

- Detach on the old machine with a time limit: the pane still waits for the limit, on every click.
- Ending and respawning the viewer pane: flicker, AppleScript on every click, a pane id that changes.
- `ssh -O exit` on any failed scan: cuts a healthy session on the sibling profile because one scan was slow.
- A new `ControlPath` name to force keepalive on old masters: two masters per host for a while; (c) covers it.
- One refresh loop per machine: a larger rewrite, and alerts need one comparison at a time.
- A goroutine in the viewer to poll the target during a probe: `_release` already ends the probe's child.
- Grouping profiles by host to scan once: more state; in parallel and unwaited they cost nobody anything.

## Changed by review

These replace what the sections below say where they differ.

- There is no `_release` verb. The release is `viewer.Files.Release`, run by the panel's own process (and by the
  layout's), so an open panel works after an upgrade removed its program folder. A viewer is any process whose
  command line ends ` _viewer ID`, whatever path started it.
- A down machine is due 14 s after it was last asked (`RetryDown = 14 * time.Second`, stamped with the ask's time):
  a second short of the panel's 15 s clock, so drift never skips a tick. That is the next tick for a clock ask, and
  up to 29 s after any other.
- The keyboard follows a click only once `ID.target` and `ID.target.on` are both the clicked row, within 3 s.
- Each machine's rows are compared for alerts with the time they were asked for.

## Tasks, in order

Each task: tests first, then the code; `go vet ./... && go test -race ./...` green before the next.

### 1. `internal/machine/machine.go`: keepalive, and closing a stalled connection

- `Argv`: add `-o ServerAliveInterval=5 -o ServerAliveCountMax=3` after `ConnectTimeout=5`.
- `func controlArgv(p profile.Profile, home, op string) []string`: `ssh -o ControlPath=… [-i key] [-p port] -O op -- host`.
- `var UnstickWithin = 4 * time.Second`
- `func (h Host) Unstick(ctx context.Context, p profile.Profile) (closed bool)`: local profile: false. Run `true`
  through `Run` with `UnstickWithin`; only when that ends on its deadline (`errors.Is(err, context.DeadlineExceeded)`)
  run `controlArgv(p, h.Home, "exit")` with a 2 s limit and return true. An exit 255 is an answer: nothing to close.

Tests (`machine_test.go`, a stand-in `ssh` on `PATH` that records its arguments; `UnstickWithin` set to 50 ms):
the options are in `Argv` and before `--`; a hanging `ssh` gets one `-O exit` with the same `ControlPath`; an `ssh`
that answers or exits 255 gets none; a local profile runs nothing.

### 2. `internal/viewer/viewer.go`: release, bounded switch, retry

- `Snapshot`: add `On string` (`ID.target.on`) and `Settled bool` (`ID.target` was written `settleFor = 2s` ago or
  more, by the file's time and `v.Now`).
- `Step`: add `Retry`. `Decide`: `case s.Target == key:` returns `Retry` when `force && s.On != key && s.Settled`,
  else `Ignore`. The `Respawn` case stays first.
- `Viewer`: add `Release func()` (end the viewer's own child from this side).
- `const SwitchWithin = 10 * time.Second`
- `Point`: for `Retry` write no target; return `func(context.Context) { v.write("retry", ""); v.Release() }`.
- `move`: another profile: `v.Release()` and return (no `Load`, no `Runner`). Same profile: as today under
  `context.WithTimeout(ctx, SwitchWithin)`; afterwards, when `ID.target` is still `key`: `switched` writes
  `target.on`, anything else calls `v.Release()`.

Tests (`viewer_test.go`): `Decide` table gains the `Retry` rows (forced and settled; not forced; not settled; `On`
equal). Another machine: `Release` called once, no script run (replaces `TestSelectOnAnotherMachineLetsGoOfTheOldOne`).
A switch that says nothing: `target.on` empty and `Release` called; a later pick overtook: no `Release`. The switch's
context has a deadline within `SwitchWithin` (replaces `TestASwitchIsGivenAllTheTimeItTakes`: a slow switch that is
cut is now recovered by the release, which is what the unlimited wait was protecting). `Retry` touches `ID.retry`.

### 3. `internal/layout`: `_release`, and a viewer that tells silent from gone

`procs.go`, `verbs.go`, `panes.go`, `box.go`:
- `func (b *box) release(args []string) int`: `pid` from `ID.vpid`, `pid > 1`; among `b.procs()` the process with
  that pid must satisfy `ours(cmd, b.e.Self)` with verb `_viewer` and this ID; then `b.endChildren(pid)`.
- `Verbs()`: `"_release": on((*box).release)`. `point`: `Release: func() { b.release([]string{id}) }`.
- `box.run` becomes `func(ctx context.Context, p profile.Profile, script string, args ...string) (string, error)`;
  `runner.Run` passes its `ctx` through.

`viewer.go`:
- `viewerFiles` gains `"retry"`.
- `type presence int` with `there`, `gone`, `silent`; `const probeWithin = 8 * time.Second`.
- `func exitCode(err error) int`: through `errors.As` to `interface{ ExitCode() int }`; -1 when it has none.
- `func (b *box) present(p profile.Profile, session string) presence`: `Has` under `probeWithin`; nil: there; exit
  code 1: gone; else silent. `there()` stays as `present(...) == there` for `wait`.
- `type watch struct { ended []string; silent int }`; `func (b *box) viewerTurn(id string, w watch) watch`.
  After the profile loads and any `wait`:
  1. write `target.on`, remove `ID.retry`; if `ID.target` is no longer `target`, return `watch{}`;
  2. an SSH profile prints `  connecting to PROFILE ...` (tmux then takes the screen);
  3. `err := b.tty(...)`; when `err != nil` print `tidy` (leave the alternate screen, mouse reporting off, cursor on);
  4. the `.on` adjustment as today; if `ID.target` is no longer `target`, return `watch{}` **before any probe**;
  5. `exitCode(err) == 255` on an SSH profile is silent; otherwise `present`; check `ID.target` again;
  6. there: `left(…, false, …)`; gone: `left(…, true, …)`; silent: `b.unanswered(id, target, prof, session, w)`.
- `func (b *box) unanswered(id, target, prof, session string, w watch) watch`: write `target.on` empty; print, in the
  default colour, at most 72 columns:
  `PROFILE is not answering.` / `SESSION keeps running there. Trying again in N s.` /
  `Click its row to try now, or pick another row.`; then sleep 200 ms at a time up to `retryPause(w.silent)` (3 s the
  first time, 10 s after), ending early when `ID.target` changed (return `watch{}`) or `ID.retry` exists (remove it).
  Return `watch{ended: w.ended, silent: w.silent + 1}`. It writes neither `ID.follow` nor `ID.target`.

`scripts/viewer-attach.sh` (POSIX sh), after the `has-session` line:
```sh
d="$HOME/.cache/iroost-viewer"; mkdir -p "$d"
o=$(cat "$d/$1" 2>/dev/null); op=$(cat "$d/$1.pid" 2>/dev/null)
[ -n "$o" ] && [ -n "$op" ] && tmux list-clients -F '#{client_tty} #{client_pid}' 2>/dev/null | grep -qx "$o $op" &&
  tmux detach-client -t "$o" 2>/dev/null
tty >"$d/$1"; echo $$ >"$d/$1.pid"
```
(`viewer-exec.sh` ends in `exec tmux attach`, so the client keeps this shell's pid.)

Tests (`viewer_test.go`, `procs_test.go`, `verbs_test.go`, `scripts_test.go`; the fake `sleep` only adds up):
- the fake machine answers with an error type that has `ExitCode()`: 1 for a missing session, 255 for no answer;
- no answer after the attach: target and highlight unchanged, no `ID.follow`, `target.on` empty, the words printed,
  3 s slept, then the same session attached again; a second silence sleeps 10 s;
- a pick during the pause ends it within one 200 ms step; `ID.retry` ends it and is removed;
- `has-session` exit 1 still moves to the first session left and writes `ID.follow` (existing test, new error type);
- the target changed while attached: the machine is asked nothing (`asked == 0`);
- an SSH attach that returns 255 asks nothing and reads as silent;
- `_release`: ends only the children of a process that is `SELF _viewer ID`; a reused pid (another command line),
  pid 0 or 1, or no `ID.vpid`: no signal;
- `viewer-attach.sh` with a stand-in `tmux`: detaches when `list-clients` prints the recorded tty and pid, not
  when either differs or a file is missing; writes both files.

### 4. `internal/legacy`: wire it

- `legacy.go` `Select`: `Release: func() { b.Quiet("_release", b.ID) }`.
- `hands.go` `Clear`: `b.Quiet("_release", b.ID)` instead of `Detach`. Then delete `scripts/detach.sh`, `scripts.Detach`
  and its test line: nothing else uses them (`bin/iroost` is a shim and reads no script).
- `Bridge`: add `Unstick func(ctx context.Context, p profile.Profile) bool`, set in `New` to
  `machine.Host{Home: home}.Unstick`. `Scan`: after `collect.Scan`, for an SSH profile whose error is
  `context.DeadlineExceeded`, call it.
- `hands.go`: `const machineWithin = 20 * time.Second`; `Run`, `End` and the two calls in `Start` run under
  `context.WithTimeout(ctx, machineWithin)`.

Tests (`legacy_test.go`, `hands_test.go`): `Select` to another profile runs `_release ID` and no script on the old
machine; `Clear` the same; a scan that times out calls `Unstick` once, a scan that fails otherwise or succeeds does
not; `Run` hands its runner a deadline within 20 s.

### 5. `internal/collect/board.go`, `internal/panel/refresh.go`: nobody waits for a silent machine

`board.go`:
- `RetryDown = 14 * time.Second`; `func (b *Board) Down(name string) bool` (its last ask failed).
- `Rows`: a profile that failed and was never heard is listed, `Stale`, with no sessions; one never asked stays out.

`refresh.go`:
- `refreshState` gains `kind refreshKind`, `round int`, `asking map[string]bool` (the machines being asked; true:
  ask once more when it lands, because a person's refresh came meanwhile).
- `scanMsg` gains `round int`, `waited bool`, `asked time.Time`; new `lateMsg struct{ round int }`;
  `const patience = 2 * time.Second`.
- `startRefresh` records `r.kind`. `scan`: `r.round++`; for each profile: already in `asking`: when the kind is not
  `quiet` set its flag, and skip; not `Due` and the kind is not `loud`: skip; else `m.ask(name, !m.board.Down(name))`.
  With `inflight > 0`, add `m.opts.After(patience, lateMsg{r.round})`.
- `func (m *Model) ask(name string, waited bool) tea.Cmd`: marks `asking`, counts `inflight` when `waited`, returns
  the scan command (as today, with `round`, `waited`, `asked: r.snap`).
- `func (m *Model) late(msg lateMsg) tea.Cmd`: same round, running, `inflight > 0`: `inflight = 0`, `track()`.
- `landed`: update the board, rebuild and paint as today; read and clear `asking[name]`. Counted (`waited`, same
  round, `inflight > 0`): decrement, `track()` at zero. Otherwise, when it answered and no round is running: a
  comparison of its own (`running = true`, `snap = msg.asked`, `track()`). When its flag was set: `m.ask(name, false)`.
- `track`: compare `m.rows()` without the profiles still in `asking` (their rows are older than this round);
  `Unread` keeps all rows.

Tests (`panel_test.go`; the harness gets `hold`, a set of profile names whose `scanMsg` it keeps instead of
delivering, and `release(name)` to deliver it: a slow machine with no waiting; `lateMsg` is fired like any timer):
- a held machine: the others' rows are on screen at once; firing `lateMsg` ends the round (alerts sent, the
  spinner ends) and a queued refresh starts; the held machine is not asked a second time meanwhile;
- its late answer shows its rows and alerts for its changes; it is not asked again unless a person refreshed;
- a person's refresh while it is held: when it lands it is asked exactly once more;
- a machine known down is not waited for: the round ends with no `lateMsg`;
- `r` asks a down machine now; the 15 s clock asks it again only 14 s after it was asked (replaces the one-minute assertions in
  `panel_test.go` and `board_test.go`);
- two SSH profiles failing in the same round: one round, each asked once;
- `board_test.go`: `Down`; a failed, never-heard profile is listed with no sessions; a never-asked one is not.

### 6. The list's words, and the documents

- `internal/render/build.go` `heading`: the health word comes from a small map: `Stale` reads `not answering`
  (yellow, as today). `collect.Stale` keeps its value.
- Update what asserts the old word: `internal/render/testdata/frame-stale.txt`, `internal/panel/panel_test.go`,
  `internal/panel/list_test.go`, `tests/refresh-state.sh`.
- `docs/troubleshooting.md`: rewrite "A machine's heading says `stale`" (new word, 15 s, `r` asks now, a profile
  that never answered is listed); add "The viewer says a machine is not answering" (what it means, that the session
  keeps running, click the row to try now, `iroost profile test PROFILE`, and that after a dropped link another
  terminal may see that session at the old viewer's size until the panel shows it again); correct "A click leaves
  the keyboard in the list". Check `README.md` and `docs/remote.md` for "stale".

## Verification

```sh
go vet ./... && go test -race ./...
sh tests/refresh-state.sh && bash tests/cli.sh && python3 tests/panel-go.py
```

By hand, never on a person's servers: a temporary `HOME`, `TMUX` unset, a `tmux` stand-in first on `PATH` that
forces a socket of the test's own, stand-ins for `osascript` and `open`, and a stand-in `ssh` that hangs
(`exec sleep 300`) or prints an error and exits 255. With one local profile holding two sessions and two SSH
profiles, and `iroost _viewer ID` under `script -q /dev/null`:

1. `ssh` hangs, target an SSH session, then `iroost _goto` (or `ID.target` plus `iroost _release ID`) to a local
   one: `ID.target.on` names the local session within a second.
2. `ssh` exits 255, target an SSH session: `ID.target` unchanged after 15 s, no `ID.follow`, the pane says the
   profile is not answering.
3. A wrong tty in `~/.cache/iroost-viewer/ID`, local to local: the viewer ends on the clicked session.

## Acceptance

- With the SSH machines silent (hanging or refusing), a click on a local session shows it within a second, and a
  click with keyboard focus moves the keyboard there.
- A failed switch in place ends on the clicked session; clicking a row the viewer is not on tries again.
- A silent machine never moves the target or the highlight; the viewer names the profile, keeps trying, and leaves
  at once for another row.
- A round ends within 2 s of its start whatever one machine does; `r` asks every machine now; a machine that comes
  back is listed within about 15 s, or 30 s after an ask that was not the clock's.
- A stalled shared connection is gone within about 15 s (keepalive), or after one timed-out scan plus a 4 s silence
  for a master made before this change; a machine that answers is never cut.
- The list names the machine that is not answering, including one that never answered.
- No command sent to a machine can run for ever. No test waits on a real clock for more than tens of milliseconds.
- The keyboard still never lands in a pane showing another session; no tmux server or session is ever killed.

## Risks

- Keepalive at 15 s ends an attach that a link outage of that length would earlier have survived frozen. The
  session keeps running and the viewer reattaches by itself within 10 s of the link's return.
- `_release` costs one process start per pick across profiles (tens of milliseconds).
- Exit 255 is read as "ssh failed"; a remote command that exits 255 itself would read as silent, never as ended.
- Four existing tests change on purpose (named in tasks 2 and 5) and the `stale` golden files; a reviewer should
  see each as a decision, not as a test bent to pass.
