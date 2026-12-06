#!/usr/bin/env python3
"""The panel's terminal stays fzf's own: the real panel (_panel: fzf under a pseudo-terminal), its own tmux server,
a temporary HOME, and an osascript stand-in that takes 2 seconds (the focus call a click on a session ends with).
fzf leaves raw mode when a command it runs in its foreground takes more than a second: the terminal then echoes
every mouse report as text (^[[<0;24;10m) over the panel, and the rows that follow are drawn in the wrong place.
It checks that:

- nothing but fzf writes to the panel's terminal while it idles (no mouse-mode escapes from a poller);
- during the 3 seconds after a click on a session, with more clicks and wheel reports sent meanwhile, the terminal
  never echoes (termios ECHO stays off) and no mouse report shows as text;
- the wheel scrolls a list longer than the panel and leaves the highlight (and so the viewer) where it is;
- fzf runs the panel's commands with /bin/sh, never $SHELL (a login shell's startup files on every key and click);
- the ? key's help and a refresh's footer still work that way, and the panel still answers a key afterwards.

Run: python3 tests/panel-tty.py. Needs tmux, curl, zsh and fzf 0.74+; skips otherwise.
"""
import fcntl, json, os, pty, shutil, signal, socket, struct, subprocess, sys, tempfile, termios, threading, time
import urllib.request
from pathlib import Path

REPO = Path(__file__).resolve().parent.parent
KEY = 'iroost-test-key-0123456789abcdef'
MOUSE_ON = b'\x1b[?1000h'
N = 14  # sessions, three lines each: more than the 40-line terminal shows
fails, notes = [], {}

for c in ('tmux', 'curl', 'zsh', 'fzf'):
    if not shutil.which(c):
        print(f'skip: needs {c}'); sys.exit(0)
ver = subprocess.run(['fzf', '--version'], capture_output=True, text=True).stdout.split()[0]
if tuple(int(x) for x in ver.split('.')[:2]) < (0, 74):
    print(f'skip: needs fzf 0.74+ (found {ver})'); sys.exit(0)

T = Path(tempfile.mkdtemp(prefix='iroost-tty-')).resolve()
HOME, BIN, W, SOCK = T / 'home', T / 'bin', T / 'w', T / 'tmux.sock'
STATE = HOME / '.cache/iroost'
for d in (HOME, BIN, W, STATE):
    d.mkdir(parents=True)
RT = shutil.which('tmux')
with socket.socket() as s:
    s.bind(('127.0.0.1', 0)); port = s.getsockname()[1]


def stub(name, body):
    p = BIN / name
    p.write_text('#!/bin/sh\n' + body + '\n'); p.chmod(0o755)


# tmux: always this test's own server, whatever -L/-S the caller names.
stub('tmux', f'''n=$# skip= opts=1
while [ $n -gt 0 ]; do
  x=$1; shift; n=$((n - 1))
  if [ -n "$skip" ]; then skip=
  elif [ -n "$opts" ] && {{ [ "$x" = -L ] || [ "$x" = -S ]; }}; then skip=1
  else case $x in -*) ;; *) opts= ;; esac; set -- "$@" "$x"; fi
done
exec {RT} -S {SOCK} "$@"''')
# osascript: the slow call. A click on a session ends with one (the keyboard moves to the viewer).
stub('osascript', f'cat >/dev/null; echo osascript >>{T}/calls; sleep 2')
stub('openssl', f'echo {KEY}')
stub('fzf', f'exec {shutil.which("fzf")} "$@" --listen-unsafe={port}')
# $SHELL: a login shell that records every time something starts it.
stub('loginshell', f'echo "$*" >>{T}/shell; exec zsh "$@"')
for n in ('open', 'xdg-open', 'gh'):
    stub(n, 'exit 1')

env = {k: v for k, v in os.environ.items() if not k.startswith(('TMUX', 'XDG_', 'IROOST_', 'FZF_'))}
env.update(HOME=str(HOME), PATH=f'{BIN}:{env["PATH"]}', TERM='xterm-256color', LC_ALL='C.UTF-8', TMPDIR=str(T),
           SHELL='/bin/sh', IROOST_PRS='0', IROOST_POKEMON='off', IROOST_SPOTIFY='off',
           IROOST_PANEL_WIDTH='56', IROOST_PANEL='fzf')  # the fzf panel, also where the Go one is built
IROOST = [str(REPO / 'bin/iroost')]

prof = HOME / '.config/iroost/profiles'
prof.mkdir(parents=True)
(prof / 'local.conf').write_text(f'type=local\nrepos={W}\n')
for i in range(1, N + 1):
    subprocess.run([RT, '-S', str(SOCK), '-f', '/dev/null', 'new-session', '-d', '-s', f'loc{i:02}', '-c', str(W), '/bin/sh'],
                   check=True, env=env)
    subprocess.run([RT, '-S', str(SOCK), 'set-option', '-t', f'=loc{i:02}:', '@iroost_agent', 'term'], check=True, env=env)
# A viewer that is there (a sleep stands in for it; quitting the panel ends it), in a Ghostty split: focusing it is
# an osascript call.
viewer = subprocess.Popen(['sleep', '300'])
(STATE / '1.vterm').write_text('viewer-terminal')
(STATE / '1.vpid').write_text(str(viewer.pid))


def api(q='?limit=100', data=None):
    req = urllib.request.Request(f'http://127.0.0.1:{port}{q}', data=data, headers={'x-api-key': KEY})
    with urllib.request.urlopen(req, timeout=2) as resp:
        return resp.read().decode()


def state():
    try:
        j = json.loads(api())
    except Exception:
        return None
    return [m['text'].split('\t')[0] for m in j.get('matches', [])], (j.get('current') or {}).get('text', '').split('\t')[0]


def wait(pred, secs, step=0.02):
    end = time.monotonic() + secs
    while time.monotonic() < end:
        v = pred()
        if v:
            return v
        time.sleep(step)
    return None


def read(p):
    try:
        return p.read_text()
    except OSError:
        return ''


master, slave = pty.openpty()
fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack('HHHH', 40, 56, 0, 0))
# The pseudo-terminal is the panel's controlling terminal, as a real one is: /dev/tty opens for all its processes.
panel = subprocess.Popen(IROOST + ['_panel', '1'], stdin=slave, stdout=slave, stderr=slave, start_new_session=True,
                         env={**env, 'SHELL': str(BIN / 'loginshell')},
                         preexec_fn=lambda: fcntl.ioctl(0, termios.TIOCSCTTY, 0))
screen = bytearray()  # everything the terminal was sent: fzf's drawing, and whatever the kernel echoed


def drain():
    try:
        while (b := os.read(master, 65536)):
            screen.extend(b)
    except OSError:
        pass


threading.Thread(target=drain, daemon=True).start()


def echo_on():
    return bool(termios.tcgetattr(slave)[3] & termios.ECHO)


def send(seq):
    os.write(master, seq)


def run():
    st = wait(lambda: (s := state()) and sum(k.startswith('local/loc') for k in s[0]) == N and s, 15)
    if not st:
        fails.append('the panel never listed its sessions (fixture)')
        return
    wait(lambda: not (STATE / '1.rflock').exists(), 10)
    time.sleep(1.5)
    if echo_on():
        fails.append('the terminal echoes before anything was clicked (fixture)')

    # Idle: only fzf writes to its terminal. A poller's mouse-mode escapes would land in the middle of fzf's drawing.
    m0 = bytes(screen).count(MOUSE_ON)
    time.sleep(2.5)
    notes['mouse_mode_writes_while_idle'] = bytes(screen).count(MOUSE_ON) - m0
    if notes['mouse_mode_writes_while_idle']:
        fails.append(f'idle: mouse reporting was switched on {notes["mouse_mode_writes_while_idle"]} time(s) in 2.5s '
                     f'by something other than fzf')

    # The wheel scrolls the view: the highlight, and so the viewer's session, stays (it would only move to stay in view).
    send(b'\x1b[B' * 5)
    before = wait(lambda: (s := state()) and s[1] == 'local/loc05' and s, 3)
    if not before:
        fails.append(f'wheel: five down keys did not reach local/loc05 (fixture): {state() and state()[1]}')
        return
    send(b'\x1b[<65;10;20M' * 2)
    time.sleep(0.8)
    after = state()
    notes['wheel_moved_highlight'] = bool(after and before[1] != after[1])
    if not after:
        fails.append('wheel: the panel stopped answering')
    elif before[1] != after[1]:
        fails.append(f'wheel: the highlight moved from {before[1]} to {after[1]}')

    # A click on a session that is not the one shown: _tap > _go > _select > _focus, 2 seconds of osascript.
    row = None
    for y in range(4, 16):
        send(f'\x1b[<0;10;{y}M\x1b[<0;10;{y}m'.encode())
        if wait(lambda: 'osascript' in read(T / 'calls'), 1.2, 0.01):
            row = y; break
    notes['clicked_row'] = row
    if not row:
        fails.append('click: no row started the slow focus call (fixture)')
        return
    mark, t0, echoed = len(screen), time.monotonic(), []
    sent = False
    while time.monotonic() - t0 < 3:
        if echo_on():
            echoed.append(round(time.monotonic() - t0, 2))
        if not sent and time.monotonic() - t0 > 1.4:
            # What a person does while nothing seems to happen: clicks again, turns the wheel.
            send(b'\x1b[<0;24;10M\x1b[<0;24;10m\x1b[<0;21;10M\x1b[<0;21;10m' + b'\x1b[<64;21;10M' * 3 + b'\x1b[<65;21;10M' * 3)
            sent = True
        time.sleep(0.02)
    shown = bytes(screen[mark:])
    notes['echo_on_s'] = echoed[:1] + echoed[-1:] if echoed else []
    notes['mouse_reports_on_screen'] = shown.count(b'^[[<')
    if echoed:
        fails.append(f'click: the terminal echoed its input from {echoed[0]}s to {echoed[-1]}s after the click '
                     f'(fzf left raw mode: a command ran in its foreground for over a second)')
    if b'^[[<' in shown:
        fails.append(f'click: {shown.count(b"^[[<")} mouse report(s) were printed on the panel as text')
    if not read(STATE / '1.target').startswith('local/loc'):
        fails.append(f'click: the viewer was not pointed at the session (target: {read(STATE / "1.target")!r})')

    # fzf starts the panel's commands with /bin/sh: $SHELL (zsh and its startup files) never runs for a key or click.
    notes['login_shells_started'] = len(read(T / 'shell').splitlines())
    if notes['login_shells_started']:
        fails.append(f'shell: fzf started $SHELL {notes["login_shells_started"]} time(s), e.g. '
                     f'{read(T / "shell").splitlines()[0][:90]!r}')

    # Still a working panel: ? shows the keys and a key closes them; r refreshes (the footer says so); down moves.
    wait(lambda: 'osascript' not in subprocess.run(['ps', '-axo', 'command'], capture_output=True, text=True).stdout or None, 6, 0.2)
    time.sleep(0.3)
    mark = len(screen)
    send(b'?')
    if not wait(lambda: b'glyphs' in bytes(screen[mark:]), 5):
        fails.append('?: the keys were not shown')
    send(b' ')
    time.sleep(0.5)
    mark = len(screen)
    send(b'r')
    if not wait(lambda: 'refreshed' in bytes(screen[mark:]).decode(errors='replace'), 8):
        fails.append('r: the footer never said "refreshed"')
    s0 = state()
    send(b'\x1b[A' if s0 and s0[0] and s0[1] == s0[0][-1] else b'\x1b[B')
    if not wait(lambda: (s := state()) and s0 and s[1] != s0[1], 3):
        fails.append('key: an arrow key moved nothing after the click')
    if echo_on():
        fails.append('the terminal echoes at the end')


try:
    run()
finally:
    try:
        send(b'q')
        panel.wait(10)
    except subprocess.TimeoutExpired:
        fails.append('quit: the panel did not end')
    try:
        os.killpg(panel.pid, signal.SIGKILL)
    except OSError:
        pass
    viewer.kill()
    subprocess.run([RT, '-S', str(SOCK), 'kill-server'], capture_output=True)
    shutil.rmtree(T, ignore_errors=True)

print(json.dumps(notes, sort_keys=True))
for f in fails:
    print('FAIL:', f)
print('ok' if not fails else f'{len(fails)} failure(s)')
sys.exit(1 if fails else 0)
