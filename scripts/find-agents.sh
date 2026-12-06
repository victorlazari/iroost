f() { command -v "$1" 2>/dev/null || { [ -x "$2" ] && echo "$2"; }; }
echo "claude=$(f claude "$HOME/.local/bin/claude")"; echo "agy=$(f agy "$HOME/.local/bin/agy")"
echo "opencode=$(f opencode "$HOME/.opencode/bin/opencode")"
