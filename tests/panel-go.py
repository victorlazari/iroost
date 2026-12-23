#!/usr/bin/env python3
"""The panel under a real terminal: `iroost _panel` (the Go binary) runs it in a pane of this test's own tmux
server, which is the terminal that draws it. The sessions it lists live on a second server of this test, under a
temporary HOME. An osascript stand-in takes 2 seconds, as the focus call a click ends with can. An fzf stand-in
records every call: there must be none.
It checks that:

- `iroost _panel` runs the panel in its own process;
- the sessions are listed, the first one goes to the viewer, and the arrow keys move the highlight and the viewer;
- thirty wheel events scroll the list and leave the highlight, and so the viewer, where it is;
- a click on a session points the viewer at it, and keys still answer while the slow focus call runs;
- r refreshes (the footer says so) and a session that ended leaves the list;
- ? shows the keys in the panel; m opens a row's menu, and esc closes it;
- a new terminal session from the menu is named in a prompt, started, listed and shown; a session is renamed from
  the menu; x asks, and y ends the session;
- a resize redraws to the new size; q ends the panel and closes the viewer;
- nothing ever started fzf;
- with pictures on (Kitty graphics), a sprite is sent to the terminal before the cells that show it, in true color;
- with a mascot pack as the theme, its pictures go under image ids above 255, and h pets the highlighted session's
  mascot: one small file, the picture drawn again.

Run: python3 tests/panel-go.py. Needs tmux, and Go to build iroost (or IROOST_BIN, a built one); skips otherwise.
"""
import fcntl, os, pty, re, select, shutil, struct, subprocess, sys, tempfile, termios, time
from pathlib import Path

REPO = Path(__file__).resolve().parent.parent
N = 14  # sessions, three lines each: more than the 40-line terminal shows
fails = []

for c in ('tmux',) + (() if os.environ.get('IROOST_BIN') else ('go',)):
    if not shutil.which(c):
        print(f'skip: needs {c}'); sys.exit(0)

T = Path(tempfile.mkdtemp(prefix='iroost-go-')).resolve()
HOME, BIN, W, SOCK, TERM_SOCK = T / 'home', T / 'bin', T / 'w', T / 'tmux.sock', T / 'term.sock'
STATE = HOME / '.cache/iroost'
IROOST = T / 'app' / 'iroost'  # a path of this test's own: `_quit` and `close` never match another iroost
for d in (HOME, BIN, W, STATE, IROOST.parent):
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
stub('fzf', f'echo "fzf $*" >>{T}/fzf-calls; exit 1')

env = {k: v for k, v in os.environ.items() if not k.startswith(('TMUX', 'XDG_', 'IROOST_', 'FZF_'))}
env.update(HOME=str(HOME), PATH=f'{BIN}:{env["PATH"]}', LC_ALL='C.UTF-8', TMPDIR=str(T), SHELL='/bin/sh',
           IROOST_PRS='0', IROOST_POKEMON='off', IROOST_SPOTIFY='off', IROOST_PANEL_WIDTH='56',
           IROOST_NOTIFY='off', IROOST_SOUND='off')

if os.environ.get('IROOST_BIN'):
    shutil.copy(os.environ['IROOST_BIN'], IROOST)
else:
    build = subprocess.run(['go', 'build', '-o', str(IROOST), './cmd/iroost'], cwd=REPO, capture_output=True, text=True)
    if build.returncode:
        print('FAIL: go build ./cmd/iroost\n' + build.stderr); sys.exit(1)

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
# A viewer that is there, in a Ghostty split: focusing it is an osascript call. A shell stands in for it, and says, as
# a viewer does, which session it is on (ID.target.on): the keyboard is moved only once that is the one clicked. While
# the file `deaf` is there it says nothing, as a viewer still on another session.
viewer = subprocess.Popen(['sh', '-c', 'while :; do [ -e "$1/deaf" ] || cp "$1/1.target" "$1/1.target.on" 2>/dev/null; '
                           'sleep 0.05; done', 'sh', str(STATE)])
(STATE / '1.vterm').write_text('viewer-terminal')
(STATE / '1.vpid').write_text(str(viewer.pid))
(STATE / '1.me').write_text('panel-terminal')


def start(extra=''):
    exports = ''.join(f"export {k}='{v}'\n" for k, v in env.items() if k.isidentifier() and "'" not in v)
    (T / 'start').write_text(f'#!/bin/sh\nunset TMUX TMUX_PANE\n{exports}{extra}\nexec {IROOST} _panel 1\n')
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
        if os.environ.get('IROOST_TEST_SCREEN'):  # what the panel showed when it failed
            print(f'--- {message}\n' + '\n'.join(screen()))
    return ok


def run():
    start()
    if not check(wait(lambda: shows('loc01') and shows('[≡ menu]'), 20), 'the panel never listed its sessions'):
        return
    check(running(f'{IROOST} _panel 1'), 'the panel is not this iroost')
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
    calls, deaf = T / 'calls', STATE / 'deaf'
    deaf.touch()
    raw(f'\x1b[<0;10;{row}M\x1b[<0;10;{row}m')
    check(wait(lambda: target() == 'local/loc02', 3), f'click: the viewer was not pointed at the session ({target()!r})')
    time.sleep(0.5)
    check(not calls.exists(), 'click: the keyboard was moved before the viewer was on the session')
    deaf.unlink()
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

    # ?: the keys show in the panel itself, until a key.
    raw('?')
    check(wait(lambda: shows('iroost keys') and shows('press a key'), 5), '?: the keys were not shown')
    raw(' ')
    check(wait(lambda: shows('[≡ menu]') and not shows('iroost keys'), 5), '?: the panel did not come back')

    # m: the row's menu, over the list; esc closes it.
    keys('Home', 'Down')
    check(wait(lambda: highlighted() == 'loc01', 3), f'menu: the highlight is on {highlighted()}')
    raw('m')
    check(wait(lambda: shows('view it here') and shows('rename it'), 5), 'm: the row menu did not open')
    keys('Escape')
    check(wait(lambda: shows('[≡ menu]') and not shows('rename it'), 5), 'm: esc did not close the menu')

    # A new terminal session from the menu: its name is typed in a prompt; it starts, is listed and shown.
    raw('m')
    if check(click('new terminal on this machine'), 'new: the menu has no "new terminal on this machine"'):
        check(wait(lambda: shows('type a name'), 5), 'new: no prompt for the name')
        raw('fresh')
        keys('Enter')
        check(wait(lambda: sessions('has-session', '-t', '=fresh').returncode == 0, 10), 'new: the session was not started')
        check(wait(lambda: shows('fresh') and shows('[≡ menu]'), 10), 'new: the session is not listed')
        check(wait(lambda: target() == 'local/fresh', 5), f'new: the viewer does not show it ({target()!r})')

    # Rename it from its menu.
    if check(wait(lambda: highlighted_name() == 'fresh', 5), f'rename: the highlight is on {highlighted_name()!r}'):
        raw('m')
        if check(click('rename it'), 'rename: the menu has no "rename it"'):
            check(wait(lambda: shows('Rename fresh to'), 5), 'rename: no prompt')
            raw('renamed')
            keys('Enter')
            check(wait(lambda: sessions('has-session', '-t', '=renamed').returncode == 0, 10), 'rename: tmux has no session "renamed"')
            check(wait(lambda: shows('renamed') and shows('[≡ menu]'), 10), 'rename: the list does not show the new name')
            check(wait(lambda: target() == 'local/renamed', 5), f'rename: the viewer did not follow ({target()!r})')

    # x asks first; another key keeps the session, y ends it.
    if check(wait(lambda: highlighted_name() == 'renamed', 5), f'end: the highlight is on {highlighted_name()!r}'):
        raw('x')
        check(wait(lambda: shows('[y/N]'), 5), 'x: no question')
        raw('n')
        time.sleep(0.5)
        check(sessions('has-session', '-t', '=renamed').returncode == 0, 'x: a key other than y ended the session')
        raw('x')
        check(wait(lambda: shows('[y/N]'), 5), 'x: no question the second time')
        raw('y')
        check(wait(lambda: sessions('has-session', '-t', '=renamed').returncode != 0, 10), 'x: y did not end the session')
        check(wait(lambda: not shows('renamed') and shows('[≡ menu]'), 10), 'x: the ended session is still listed')

    term('resize-window', '-t', 'term', '-x', '70', '-y', '24')
    check(wait(lambda: len(screen()) > 23 and '[≡ menu]' in screen()[23], 5),
          'resize: the footer is not on the last line of the new size')

    keys('q')
    check(wait(lambda: term('has-session', '-t', 'term').returncode != 0, 10), 'q: the panel did not end')
    check(wait(lambda: viewer.poll() is not None, 5), 'q: the viewer was not closed (_quit)')

    check(not (T / 'fzf-calls').exists(), f'fzf was started: {(T / "fzf-calls").read_text() if (T / "fzf-calls").exists() else ""}')
    pictures()
    mascots()


def click(text):
    """Click the screen line that holds text; False when it is not there."""
    row = wait(lambda: next((y for y, line in enumerate(screen(), 1) if text in line), None), 5)
    if row:
        raw(f'\x1b[<0;10;{row}M\x1b[<0;10;{row}m')
    return bool(row)


def highlighted_name():
    for line in screen():
        if line.startswith('▌'):
            words = line[1:].split()
            return words[1] if len(words) > 1 else None
    return None


def pictures():
    """The panel alone on a pseudo-terminal that says it draws pictures: what it writes, byte for byte."""
    art = STATE / 'pokemon-art/0025'
    art.mkdir(parents=True)
    (art / 'term.png').write_bytes(b'PNGDATA')
    (art / 'term.ans').write_text('a\nb\nc\n')
    (STATE / 'pokemon/local').mkdir(parents=True, exist_ok=True)
    (STATE / 'pokemon/local/loc01').write_text('25')
    for n in ('curl', 'magick'):
        stub(n, 'exit 1')
    (STATE / '2.me').write_text('panel-terminal')
    # As wide as the terminal already: the split is not narrowed (that asks Ghostty, two seconds a call here).
    e = dict(env, IROOST_POKEMON='sprite', IROOST_POKEMON_IMAGES='1', IROOST_PANEL_WIDTH='70', TERM='xterm-256color')
    e.pop('COLORTERM', None)
    fd, slave = pty.openpty()
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack('HHHH', 40, 70, 0, 0))
    panel = subprocess.Popen([str(IROOST), '_panel', '2'], env=e, stdin=slave, stdout=slave, stderr=slave, start_new_session=True)
    os.close(slave)
    out, end = b'', time.monotonic() + 6
    while time.monotonic() < end and out.count('\U0010EEEE'.encode()) < 30:
        if select.select([fd], [], [], 0.2)[0]:
            try:
                out += os.read(fd, 65536)
            except OSError:
                break
    panel.kill()
    panel.wait(timeout=5)
    os.close(fd)
    text = out.decode('utf-8', 'replace')
    sent, cell = text.find('\x1b_Ga=T,f=100,t=d,i=25,U=1,c=10,r=3,q=2'), text.find('\U0010EEEE')
    check(sent >= 0, 'pictures: the sprite was not sent to the terminal')
    check(0 <= sent < cell, 'pictures: the cells that show the sprite were drawn before it was sent')
    check('\x1b[38;2;0;0;25' in text, 'pictures: the cells do not name picture 25 by their color')


def mascots():
    """A mascot pack on a pseudo-terminal that draws pictures: ids above 255, and h pets the highlighted session."""
    (STATE / '3.me').write_text('panel-terminal')
    e = dict(env, IROOST_MASCOT_THEME='cats', IROOST_POKEMON='sprite', IROOST_POKEMON_IMAGES='1', IROOST_PANEL_WIDTH='70',
             TERM='xterm-256color')
    e.pop('COLORTERM', None)
    fd, slave = pty.openpty()
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack('HHHH', 40, 70, 0, 0))
    panel = subprocess.Popen([str(IROOST), '_panel', '3'], env=e, stdin=slave, stdout=slave, stderr=slave, start_new_session=True)
    os.close(slave)

    def read_for(secs, until):
        out, end = b'', time.monotonic() + secs
        while time.monotonic() < end and not until(out):
            if select.select([fd], [], [], 0.2)[0]:
                try:
                    out += os.read(fd, 65536)
                except OSError:
                    break
        return out

    out = read_for(8, lambda o: o.count('\U0010EEEE'.encode()) >= 30)
    stats = STATE / 'pet-stats/local/loc01.json'
    # The panel is in its first screen; h pets the highlighted session (loc01).
    os.write(fd, b'h')
    out += read_for(6, lambda o: stats.exists())
    out += read_for(1, lambda o: False)
    panel.kill()
    panel.wait(timeout=5)
    os.close(fd)
    text = out.decode('utf-8', 'replace')
    ids = [int(i) for i in re.findall(r'\x1b_Ga=T,f=100,t=d,i=(\d+),U=1,c=10,r=3,q=2', text)]
    check(ids and all(i > 255 for i in ids), f'mascots: picture ids {ids[:5]} are not all above 255')
    check(bool(ids) and any(f'\x1b[38;2;{i >> 16 & 255};{i >> 8 & 255};{i & 255}m' in text for i in ids),
          'mascots: the cells do not name a picture by its three bytes')
    check(stats.exists() and '"pets":1' in stats.read_text(), 'mascots: h did not count a pet')
    check(len(set(ids)) >= 2, 'mascots: the reaction was not drawn as another picture')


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
