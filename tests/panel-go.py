#!/usr/bin/env python3
"""The Go panel (cmd/iroost-panel) under a real terminal: `iroost _panel` starts it (the switch), in a pane of this
test's own tmux server, which is the terminal that draws it. The sessions it lists live on a second server of this
test, under a temporary HOME. An osascript stand-in takes 2 seconds, as the focus call a click ends with can.
It checks that:

- `iroost _panel` runs the Go panel when it is built, and the fzf panel with IROOST_PANEL=fzf;
- the sessions are listed, the first one goes to the viewer, and the arrow keys move the highlight and the viewer;
- thirty wheel events scroll the list and leave the highlight, and so the viewer, where it is;
- a click on a session points the viewer at it, and keys still answer while the slow focus call runs;
- r refreshes (the footer says so) and a session that ended leaves the list;
- ? shows the keys and gives the terminal back; a resize redraws to the new size; q ends the panel.

Run: python3 tests/panel-go.py. Needs tmux, zsh and Go; skips otherwise.
"""
import os, shutil, subprocess, sys, tempfile, time
from pathlib import Path

REPO = Path(__file__).resolve().parent.parent
N = 14  # sessions, three lines each: more than the 40-line terminal shows
fails = []

for c in ('tmux', 'zsh', 'go'):
    if not shutil.which(c):
        print(f'skip: needs {c}'); sys.exit(0)

T = Path(tempfile.mkdtemp(prefix='iroost-go-')).resolve()
HOME, BIN, W, SOCK, TERM_SOCK = T / 'home', T / 'bin', T / 'w', T / 'tmux.sock', T / 'term.sock'
STATE = HOME / '.cache/iroost'
PANEL = T / 'iroost-panel'
for d in (HOME, BIN, W, STATE):
    d.mkdir(parents=True)
RT = shutil.which('tmux')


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
stub('osascript', f'cat >/dev/null; echo osascript >>{T}/calls; sleep 2')
for n in ('open', 'xdg-open', 'gh'):
    stub(n, 'exit 1')

env = {k: v for k, v in os.environ.items() if not k.startswith(('TMUX', 'XDG_', 'IROOST_', 'FZF_'))}
env.update(HOME=str(HOME), PATH=f'{BIN}:{env["PATH"]}', LC_ALL='C.UTF-8', TMPDIR=str(T), SHELL='/bin/sh',
           IROOST_PRS='0', IROOST_POKEMON='off', IROOST_SPOTIFY='off', IROOST_PANEL_WIDTH='56',
           IROOST_NOTIFY='off', IROOST_SOUND='off', IROOST_PANEL_BIN=str(PANEL))

build = subprocess.run(['go', 'build', '-o', str(PANEL), './cmd/iroost-panel'], cwd=REPO, capture_output=True, text=True)
if build.returncode:
    print('FAIL: go build ./cmd/iroost-panel\n' + build.stderr); sys.exit(1)

prof = HOME / '.config/iroost/profiles'
prof.mkdir(parents=True)
(prof / 'local.conf').write_text(f'type=local\nrepos={W}\n')


def sessions(*args):
    return subprocess.run([RT, '-S', str(SOCK), *args], capture_output=True, text=True, env=env)


def term(*args):
    return subprocess.run([RT, '-S', str(TERM_SOCK), *args], capture_output=True, text=True, env=env)


for i in range(1, N + 1):
    sessions('-f', '/dev/null', 'new-session', '-d', '-s', f'loc{i:02}', '-c', str(W), '/bin/sh')
    sessions('set-option', '-t', f'=loc{i:02}:', '@iroost_agent', 'term')
# A viewer that is there (a sleep stands in for it), in a Ghostty split: focusing it is an osascript call.
viewer = subprocess.Popen(['sleep', '300'])
(STATE / '1.vterm').write_text('viewer-terminal')
(STATE / '1.vpid').write_text(str(viewer.pid))
(STATE / '1.me').write_text('panel-terminal')


def start(extra=''):
    exports = ''.join(f"export {k}='{v}'\n" for k, v in env.items() if k.isidentifier() and "'" not in v)
    (T / 'start').write_text(f'#!/bin/sh\nunset TMUX TMUX_PANE\n{exports}{extra}\nexec {REPO}/bin/iroost _panel 1\n')
    (T / 'start').chmod(0o755)
    term('-f', '/dev/null', 'new-session', '-d', '-s', 'term', '-x', '56', '-y', '40', str(T / 'start'))


def screen():
    return term('capture-pane', '-p', '-t', 'term').stdout.split('\n')


def shows(text):
    return any(text in line for line in screen())


def highlighted():
    for line in screen():
        if line.startswith('▌') and 'loc' in line:
            return 'loc' + line.split('loc', 1)[1][:2]
    return None


def target():
    try:
        return (STATE / '1.target').read_text()
    except OSError:
        return ''


def keys(*names):
    term('send-keys', '-t', 'term', *names)


def raw(text):
    term('send-keys', '-t', 'term', '-l', text)


def wait(pred, secs, step=0.05):
    end = time.monotonic() + secs
    while time.monotonic() < end:
        v = pred()
        if v:
            return v
        time.sleep(step)
    return None


def running(what):
    return what in subprocess.run(['ps', '-axo', 'command'], capture_output=True, text=True).stdout


def check(ok, message):
    if not ok:
        fails.append(message)
    return ok


def run():
    start()
    if not check(wait(lambda: shows('loc01') and shows('[≡ menu]'), 20), 'the panel never listed its sessions'):
        return
    check(running(f'{PANEL} --id 1'), 'switch: iroost _panel did not start the Go panel')
    check(wait(lambda: target() == 'local/loc01', 5), f'start: the first session did not go to the viewer ({target()!r})')
    check(wait(lambda: highlighted() == 'loc01', 3), f'start: the highlight is on {highlighted()}')

    keys('Down', 'Down', 'Down', 'Down')
    check(wait(lambda: highlighted() == 'loc05', 3), f'keys: four downs put the highlight on {highlighted()}')
    check(wait(lambda: target() == 'local/loc05', 3), f'keys: the viewer did not follow the highlight ({target()!r})')

    # A flick of the wheel: thirty reports at once. The list moves; the highlight and the viewer do not.
    raw('\x1b[<65;10;20M' * 30)
    check(wait(lambda: not shows('loc01') and shows(f'loc{N:02}'), 3), 'wheel: thirty events down did not scroll the list')
    time.sleep(0.6)
    check(target() == 'local/loc05', f'wheel: the viewer moved to {target()!r}')
    raw('\x1b[<64;10;20M' * 60)
    check(wait(lambda: shows('loc01'), 3), 'wheel: sixty events up did not scroll back to the top')

    # A click on a session: the viewer is pointed at it, then the keyboard moves there (2 seconds of osascript).
    row = next((y for y, line in enumerate(screen(), 1) if 'loc02' in line), None)
    if not check(row, 'click: loc02 is not on screen (fixture)'):
        return
    raw(f'\x1b[<0;10;{row}M\x1b[<0;10;{row}m')
    check(wait(lambda: target() == 'local/loc02', 3), f'click: the viewer was not pointed at the session ({target()!r})')
    calls = T / 'calls'
    check(wait(lambda: calls.exists() and 'osascript' in calls.read_text(), 3), 'click: the keyboard was not moved to the viewer')
    t0 = time.monotonic()
    keys('Down')
    moved = wait(lambda: highlighted() == 'loc03', 1, 0.02)
    check(moved and time.monotonic() - t0 < 1, 'click: a key waited for the slow focus call')

    # r: the footer spins, says refreshed, and comes back; a session that ended is gone.
    sessions('kill-session', '-t', f'=loc{N:02}')
    keys('r')
    check(wait(lambda: shows('refreshing') or shows('refreshed'), 3, 0.02), 'r: the footer never said it was refreshing')
    check(wait(lambda: shows('[↻]'), 8), 'r: the footer did not come back to [↻]')
    keys('End')
    check(wait(lambda: shows(f'loc{N - 1:02}') and not shows(f'loc{N:02}'), 5), 'r: the session that ended is still listed')

    # ?: the keys take the terminal, and give it back.
    raw('?')
    check(wait(lambda: shows('glyphs'), 5), '?: the keys were not shown')
    raw(' ')
    check(wait(lambda: shows('[≡ menu]') and not shows('glyphs'), 5), '?: the panel did not come back')

    term('resize-window', '-t', 'term', '-x', '70', '-y', '24')
    check(wait(lambda: len(screen()) > 23 and '[≡ menu]' in screen()[23], 5),
          'resize: the footer is not on the last line of the new size')

    keys('q')
    check(wait(lambda: term('has-session', '-t', 'term').returncode != 0, 10), 'q: the panel did not end')
    check((STATE / '1.quit').exists(), 'q: the viewer was not told to close (_quit)')

    # IROOST_PANEL=fzf: the same command runs the fzf panel.
    if shutil.which('fzf'):
        start("export IROOST_PANEL=fzf")
        up = wait(lambda: running('fzf --ansi --read0'), 10)
        check(up and not running(f'{PANEL} --id 1'), 'switch: IROOST_PANEL=fzf did not start the fzf panel')
        term('kill-server')


try:
    run()
finally:
    viewer.kill()
    for s in (TERM_SOCK, SOCK):
        subprocess.run([RT, '-S', str(s), 'kill-server'], capture_output=True)
    subprocess.run(['pkill', '-f', str(T)], capture_output=True)
    shutil.rmtree(T, ignore_errors=True)

for f in fails:
    print('FAIL:', f)
print('ok' if not fails else f'{len(fails)} failure(s)')
sys.exit(1 if fails else 0)
