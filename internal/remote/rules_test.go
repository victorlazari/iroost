package remote

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
)

const u1 = "0f9d2c1e-aaaa-4bbb-8ccc-123456789abc"

func TestADurationIsHoursMinutesOrSecondsAndMoreThanZero(t *testing.T) {
	for in, want := range map[string]int{"8h": 28800, "90m": 5400, "1h30m": 5400, "45s": 45, "1h1m1s": 3661} {
		if got, err := seconds(in, "--ttl"); err != nil || got != want {
			t.Errorf("%s = %d, %v; want %d", in, got, err, want)
		}
	}
	for in, want := range map[string]string{
		"":     "--ttl takes hours, minutes or seconds, like 8h, 90m or 1h30m (got '')",
		"8":    "--ttl takes hours, minutes or seconds, like 8h, 90m or 1h30m (got 8)",
		"8d":   "--ttl takes hours, minutes or seconds, like 8h, 90m or 1h30m (got 8d)",
		"h":    "--ttl takes hours, minutes or seconds, like 8h, 90m or 1h30m (got h)",
		"1 h":  "--ttl takes hours, minutes or seconds, like 8h, 90m or 1h30m (got '1 h')",
		"0h0m": "--ttl must be more than 0",
	} {
		if _, err := seconds(in, "--ttl"); err == nil || err.Error() != want {
			t.Errorf("%q: %v, want %s", in, err, want)
		}
	}
}

func TestAPasswordHasTheLengthAskedForAndNoLookAlikes(t *testing.T) {
	seen := map[string]bool{}
	for _, n := range []int{12, 16, 56} {
		pw := password(n)
		if len(pw) != n || strings.ContainsAny(pw, "0O1lI+/=") || !regexp.MustCompile(`^[A-Za-z2-9]+$`).MatchString(pw) || seen[pw] {
			t.Fatalf("password(%d) = %q", n, pw)
		}
		seen[pw] = true
	}
}

func TestThePasswordLengthIsTwelveOrMore(t *testing.T) {
	for in, want := range map[string]int{"": 16, "12": 12, "40": 40} {
		if n, err := passwordLength(in); err != nil || n != want {
			t.Errorf("%q = %d, %v", in, n, err)
		}
	}
	for _, in := range []string{"11", "0", "x", "-12", "1e2"} {
		if _, err := passwordLength(in); err == nil || err.Error() != "IROOST_REMOTE_PWLEN must be 12 or more (got "+in+")" {
			t.Errorf("%q: %v", in, err)
		}
	}
}

func TestANewUUIDIsALowercaseVersion4(t *testing.T) {
	a, b := newUUID(), newUUID()
	if !isUUID(a) || a == b || a[14] != '4' || !strings.ContainsRune("89ab", rune(a[19])) {
		t.Fatalf("%s %s", a, b)
	}
	for _, bad := range []string{"", "abc", strings.ToUpper(u1), u1 + "0", "0f9d2c1e-aaaa-4bbb-8ccc-123456789abg", "../../etc/passwd-aaaa-4bbb-8ccc-1234"} {
		if isUUID(bad) {
			t.Errorf("%q passes for a UUID", bad)
		}
	}
}

func TestAProcessIsOursOnlyWhenItsWholeCommandLineHoldsTheUUID(t *testing.T) {
	yes := map[string]string{
		"watch": "/x/iroost remote watch " + u1,
		"serve": "/a/Tailscale serve --yes --https=443 --set-path /" + u1 + " http://127.0.0.1:5123/" + u1,
		"gw":    "/x/iroost remote serve --listen 127.0.0.1:0 --base /" + u1 + "/ --allow a@b",
		"ttyd":  "ttyd -i /s/ttyd.sock -b /" + u1 + " -W -m 4",
	}
	for what, args := range yes {
		if !ours(args, what, u1) {
			t.Errorf("%s not recognized: %s", what, args)
		}
		for other := range yes {
			if other != what && ours(args, other, u1) {
				t.Errorf("%s taken for %s", what, other)
			}
		}
		if ours(args, what, "11111111-aaaa-4bbb-8ccc-123456789abc") || ours(args, what, "") || ours("", what, u1) {
			t.Errorf("%s: another UUID, none, or no process passes", what)
		}
	}
	if !ours("sh /p/tailscale serve --yes --https=443 --set-path /"+u1+" unix:/r/gw.sock", "serve", u1) {
		t.Error("a serve to a Unix socket is ours")
	}
	for what, args := range map[string]string{
		"watch": "/x/iroost remote watch " + u1 + " more",
		"serve": "/a/Tailscale serve --set-path /" + u1 + " http://127.0.0.1:x/" + u1,
		"gw":    "/x/iroost-other --base /" + u1 + "/ x",
		"ttyd":  "/x/other -i a -b /" + u1 + " -W",
		"nope":  yes["gw"],
	} {
		if ours(args, what, u1) {
			t.Errorf("%s: %s is not ours", what, args)
		}
	}
	if ours("vim serve --set-path /"+u1+" http://127.0.0.1:1/"+u1+"x", "serve", u1) {
		t.Error("serve: the target must end with the UUID")
	}
}

func TestTheSessionFileIsSortedKeyValueLinesAndNeedsAUUID(t *testing.T) {
	rs := session{"uuid": u1, "url": "https://m.ts.net/" + u1 + "/", "allow": "a@b.c", "password": "p=q"}
	text := rs.String()
	if text != "allow=a@b.c\npassword=p=q\nurl=https://m.ts.net/"+u1+"/\nuuid="+u1+"\n" {
		t.Fatalf("%q", text)
	}
	if got := parseSession(text); !reflect.DeepEqual(got, rs) {
		t.Fatalf("%v", got)
	}
	if got := parseSession("=x\n\nnoequals\nk=v\n"); !reflect.DeepEqual(got, session{"k": "v"}) {
		t.Fatalf("%v", got)
	}
}

func TestTheAuditTrailIsReadInCompleteLinesAfterAPosition(t *testing.T) {
	data := "one\ntwo\nthr"
	lines, pos := auditAfter([]byte(data), 0)
	if !reflect.DeepEqual(lines, []string{"one", "two"}) || pos != 8 {
		t.Fatalf("%v %d", lines, pos)
	}
	if lines, pos = auditAfter([]byte(data), 8); lines != nil || pos != 8 {
		t.Fatalf("a line still being written waits: %v %d", lines, pos)
	}
	if lines, pos = auditAfter([]byte(data+"ee\n"), 8); !reflect.DeepEqual(lines, []string{"three"}) || pos != 14 {
		t.Fatalf("%v %d", lines, pos)
	}
	if lines, pos = auditAfter(nil, 5); lines != nil || pos != 5 {
		t.Fatalf("no file: %v %d", lines, pos)
	}
	if lines, pos = auditAfter([]byte("ab\n"), 99); lines != nil || pos != 99 {
		t.Fatalf("a position past the end: %v %d", lines, pos)
	}
	if lines, _ = auditAfter([]byte("a\n\nb\n"), 0); !reflect.DeepEqual(lines, []string{"a", "b"}) {
		t.Fatalf("empty lines are no events: %v", lines)
	}
}

func TestAuditLinesBecomeAlerts(t *testing.T) {
	a := &alerter{}
	got := a.feed([]string{
		"2026-12-06T10:00:00Z login user=ana@x.com sid=ab12cd34",
		"2026-12-06T10:01:00Z lockout user=bob@x.com until=2026-12-06T10:16:00Z",
		"2026-12-06T10:02:00Z logout user=ana@x.com sid=ab12cd34",
		"2026-12-06T10:02:00Z idle-out user=ana@x.com sid=ab12cd34",
		"2026-12-06T10:03:00Z shutdown reason=ttl",
	}, 1000)
	want := []note{{"login", "ana@x.com logged in"}, {"lockout", "bob@x.com locked out until 10:16 (5 wrong passwords)"},
		{"ttl", "expired, turned off"}}
	if !reflect.DeepEqual(got, want) || a.ended != "ttl" {
		t.Fatalf("%v, ended %q", got, a.ended)
	}
	a = &alerter{}
	if got = a.feed([]string{"T shutdown reason=killswitch"}, 0); !reflect.DeepEqual(got, []note{{"killswitch", "turned off: 20 wrong passwords"}}) || a.ended != "killswitch" {
		t.Fatalf("%v", got)
	}
	a = &alerter{}
	if got = a.feed([]string{"T shutdown reason=signal", "T start ttl=8h", "short", "T lockout user=x until=soon"}, 0); !reflect.DeepEqual(got, []note{{"lockout", "x locked out until soon (5 wrong passwords)"}}) || a.ended != "signal" {
		t.Fatalf("%v %q", got, a.ended)
	}
}

func TestWrongPasswordsAreOneAlertAtMostEveryThirtySeconds(t *testing.T) {
	a := &alerter{}
	got := a.feed([]string{"T failure user=ana@x.com"}, 1000)
	if !reflect.DeepEqual(got, []note{{"failure", "1 wrong password (ana@x.com)"}}) {
		t.Fatalf("%v", got)
	}
	if got = a.feed([]string{"T failure user=bob@x.com", "T failure user=bob@x.com", "T failure user=eve@x.com"}, 1029); got != nil {
		t.Fatalf("29 s later they wait: %v", got)
	}
	if got = a.feed(nil, 1030); !reflect.DeepEqual(got, []note{{"failure", "3 wrong passwords (bob@x.com, eve@x.com)"}}) {
		t.Fatalf("%v", got)
	}
	if got = a.feed(nil, 2000); got != nil {
		t.Fatalf("nothing new: %v", got)
	}
	if got = a.feed([]string{"T failure user=a\x07na"}, 1059); got != nil {
		t.Fatalf("29 s after the last alert: %v", got)
	}
	a.flush = true
	if got = a.feed([]string{"T failure user=zed"}, 1059); !reflect.DeepEqual(got, []note{{"failure", "2 wrong passwords (ana, zed)"}}) {
		t.Fatalf("the last read flushes: %v", got)
	}
}

func TestALongListOfLoginsIsCut(t *testing.T) {
	if got := cut(strings.Repeat("a", 81), 80); len([]rune(got)) != 80 || !strings.HasSuffix(got, "…") {
		t.Fatalf("%q", got)
	}
	if got := cut("short", 80); got != "short" {
		t.Fatal(got)
	}
	if got := cut(strings.Repeat("é", 80), 80); got != strings.Repeat("é", 80) {
		t.Fatal("80 characters fit")
	}
}

func TestAllowedLoginsAreLowercaseWithNoSpaces(t *testing.T) {
	if got := normalAllow(" Ana@X.com , bob@github,, "); got != "ana@x.com,bob@github" {
		t.Fatal(got)
	}
	if err := checkAllow("ana@x.com,bob@github"); err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]string{
		"":       "remote on: no login allowed in",
		"ana":    "not a Tailscale login (like you@example.com): ana",
		"a@b,@c": "not a Tailscale login (like you@example.com): @c",
		"a@b@c":  "not a Tailscale login (like you@example.com): a@b@c",
		"a@b,c@": "not a Tailscale login (like you@example.com): c@",
	} {
		if err := checkAllow(in); err == nil || err.Error() != want {
			t.Errorf("%q: %v", in, err)
		}
	}
}

func TestOnsArguments(t *testing.T) {
	env := map[string]string{}
	get := func(k string) string { return env[k] }
	o, err := onArgs(nil, get)
	if err != nil || o.ttl != "8h" || o.from != "IROOST_REMOTE_TTL" || o.idle != "30m" || o.allow != "" {
		t.Fatalf("%+v %v", o, err)
	}
	env["IROOST_REMOTE_TTL"], env["IROOST_REMOTE_IDLE"] = "2h", "5m"
	if o, _ = onArgs(nil, get); o.ttl != "2h" || o.idle != "5m" || o.from != "IROOST_REMOTE_TTL" {
		t.Fatalf("%+v", o)
	}
	for _, args := range [][]string{{"--allow", "a@b", "--ttl", "1h"}, {"--allow=a@b", "--ttl=1h"}} {
		if o, err = onArgs(args, get); err != nil || o.allow != "a@b" || o.ttl != "1h" || o.from != "--ttl" {
			t.Fatalf("%v: %+v %v", args, o, err)
		}
	}
	const use = "usage: iroost remote on [--allow EMAIL[,EMAIL...]] [--ttl 8h] (or IROOST_REMOTE_TTL=8h; IROOST_REMOTE_IDLE=30m)"
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--nope"}, use}, {[]string{"x"}, use},
		{[]string{"--ttl"}, use + " (--ttl needs a value)"}, {[]string{"--allow"}, use + " (--allow needs a value)"},
	} {
		if _, err = onArgs(c.args, get); err == nil || err.Error() != c.want {
			t.Errorf("%v: %v", c.args, err)
		}
	}
}
