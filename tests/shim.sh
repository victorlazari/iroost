#!/bin/sh
# bin/iroost, the shim for installs made before iroost was one program (a link ~/.local/bin/iroost -> clone/bin/iroost):
# it builds the program beside itself when it is missing or older than its source, and runs it with the same words.
# A private copy of the shim with a stand-in for Go, which "builds" a program that prints its arguments.
R=$(cd "$(dirname "$0")/.." && pwd)
fail=0
say() { echo "FAIL: $*"; fail=1; }
T=$(cd "$(mktemp -d "${TMPDIR:-/tmp}/iroost-shim.XXXXXX")" && pwd -P)
trap 'rm -rf "$T"' EXIT
# Nothing here reads or writes the person's own files, whatever the program under test turns out to be.
HOME=$T/home; export HOME; unset XDG_CONFIG_HOME XDG_CACHE_HOME IROOST_CONFIG TMUX TMUX_PANE
sh -n "$R/bin/iroost" || say "bin/iroost is not POSIX sh"
[ "$(grep -cvE '^[[:space:]]*(#|$)' "$R/bin/iroost")" -le 20 ] || say "the shim is not tiny any more"

X=$T/clone; mkdir -p "$X/bin" "$X/cmd/iroost" "$X/internal/a" "$X/scripts" "$T/go" "$T/home/.local/bin" "$T/nogo"
cp "$R/bin/iroost" "$X/bin/"; : >"$X/go.mod"; : >"$X/go.sum"; : >"$X/cmd/iroost/main.go"; : >"$X/internal/a/a.go"
cat >"$T/go/go" <<GO
#!/bin/sh
echo "\$PWD: \$*" >>"$T/builds"
[ -e "$T/broken" ] && { echo "main.go:1: syntax error" >&2; exit 1; }
while [ \$# -gt 0 ]; do [ "\$1" = -o ] && out=\$2; shift; done
printf '#!/bin/sh\necho "program: \$*"\n' >"\$out"; chmod +x "\$out"
GO
chmod +x "$T/go/go"
for t in sh dirname readlink find head git cat mv rm; do ln -s "$(command -v $t)" "$T/nogo/$t" 2>/dev/null; done
builds() { wc -l <"$T/builds" 2>/dev/null | tr -d ' '; }
ln -s "$X/bin/iroost" "$T/home/.local/bin/iroost"
run() { PATH="$T/go:$PATH" "$T/home/.local/bin/iroost" "$@" 2>&1; }

# Through the old link, from another folder: built once, in the clone, and run with the same words.
out=$(cd / && run start mac opus "two words"); rc=$?
[ $rc = 0 ] && [ "$out" = "program: start mac opus two words" ] || say "first run: rc $rc: $out"
[ "$(builds)" = 1 ] || say "the program was built $(builds) times, want 1"
grep -q "^$X: build .*-o $X/bin/iroost.bin.* ./cmd/iroost" "$T/builds" || say "not built from the clone into bin/iroost.bin: $(cat "$T/builds")"
grep -q -- '-X main.version=' "$T/builds" || say "the build does not stamp a version"
# Up to date: run, not built again.
out=$(run list); [ "$out" = "program: list" ] && [ "$(builds)" = 1 ] || say "second run built again or failed: $out"
# The source changed (a git pull): built again, once.
sleep 1; : >"$X/internal/a/a.go"
out=$(run list); [ "$out" = "program: list" ] && [ "$(builds)" = 2 ] || say "a newer source did not rebuild: $(builds) builds: $out"
out=$(run list); [ "$(builds)" = 2 ] || say "rebuilt again with nothing new"
# A relative link is followed too.
(cd "$T/home/.local/bin" && rm iroost && ln -s ../../../clone/bin/iroost iroost)
out=$(run keys); [ "$out" = "program: keys" ] || say "a relative link is not followed: $out"
# A build that fails while a program is there: said, and the one that is there runs.
sleep 1; : >"$X/cmd/iroost/main.go"; : >"$T/broken"
out=$(run list); rc=$?
[ $rc = 0 ] && echo "$out" | grep -q '^program: list$' && echo "$out" | grep -q 'syntax error' || say "a failed rebuild did not run the program it has: rc $rc: $out"
# No program and a build that fails: go's words and how to get iroost; nothing runs.
rm -f "$X/bin/iroost.bin"
out=$(run list); rc=$?
[ $rc != 0 ] && echo "$out" | grep -q 'syntax error' && echo "$out" | grep -q 'install.sh' || say "a failed first build is not explained: rc $rc: $out"
# No program and no Go: one sentence naming both ways out.
rm -f "$T/broken"
out=$(PATH="$T/nogo" "$T/home/.local/bin/iroost" list 2>&1); rc=$?
[ $rc != 0 ] && echo "$out" | grep -q 'Go' && echo "$out" | grep -q 'install.sh' || say "no Go and no program is not explained: rc $rc: $out"
[ "$(echo "$out" | wc -l | tr -d ' ')" -le 3 ] || say "the no-Go message is a wall of text"
# No Go, but a program is there (older than its source): it runs.
out=$(run list) && sleep 1 && : >"$X/go.mod"
out=$(PATH="$T/nogo" "$T/home/.local/bin/iroost" list 2>&1); rc=$?
[ $rc = 0 ] && [ "$out" = "program: list" ] || say "without Go, the program that is there did not run: rc $rc: $out"

[ $fail = 0 ] && echo ok
exit $fail
