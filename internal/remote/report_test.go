package remote

import (
	"testing"
	"time"
)

var utc = time.UTC

func at(clock string) time.Time {
	tm, _ := time.Parse("2006-01-02T15:04:05", "2026-12-06T"+clock)
	return tm
}

func TestStatusOfARemoteThatIsOn(t *testing.T) {
	rs := session{"uuid": u1, "url": "https://m.ts.net/" + u1 + "/", "allow": "ana@x.com,bob@github", "expires": itoa(at("18:00:00").Unix()),
		"idle": "45m", "gwpid": "501", "servepid": "502", "ttydpid": "503", "port": "5123"}
	lines := []string{
		"2026-12-06T10:00:00Z start ttl=8h0m0s idle=45m0s",
		"2026-12-06T10:01:00Z login user=ana@x.com sid=aa11bb22",
		"2026-12-06T10:02:00Z failure user=bob@github",
		"2026-12-06T10:03:00Z failure user=bob@github",
		"2026-12-06T10:04:00Z lockout user=bob@github until=2026-12-06T10:19:00Z",
		"2026-12-06T09:00:00Z lockout user=old@x.com until=2026-12-06T09:15:00Z",
		"2026-12-06T10:05:00Z login user=bob@github sid=cc33dd44",
	}
	got := statusText(rs, lines, at("10:10:30").In(utc), 2, true, "/r")
	want := `remote: on
  url:      https://m.ts.net/` + u1 + `/
  allowed:  ana@x.com, bob@github
  expires:  18:00 (in 7h49m)
  idle:     a browser is logged out after 45m without input
  logins:   2 (last bob@github at 10:05)
  failures: 2; locked: bob@github until 10:19
  gateway:  pid 501, 127.0.0.1:5123
  serve:    pid 502 (the path ends with it; it ends with the gateway)
  ttyd:     pid 503, 2 browser(s) connected
`
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestStatusWithNoLoginsOnAUnixSocketAndAStoppedTtyd(t *testing.T) {
	rs := session{"uuid": u1, "url": "U", "allow": "ana@x.com", "expires": itoa(at("11:00:00").Unix()), "gwpid": "7", "servepid": "8", "ttydpid": "9"}
	got := statusText(rs, []string{"2026-12-06T10:02:00Z failure user=x"}, at("10:59:59"), 0, false, "/r")
	want := `remote: on
  url:      U
  allowed:  ana@x.com
  expires:  11:00 (in 0h0m)
  idle:     a browser is logged out after 30m without input
  logins:   none yet
  failures: 1
  gateway:  pid 7, /r/gw.sock
  serve:    pid 8 (the path ends with it; it ends with the gateway)
  ttyd:     stopped (iroost remote off, then on)
`
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestStatusOfARemoteThatIsOffSaysWhenTheKillSwitchDidIt(t *testing.T) {
	if got := offText(nil, "/r"); got != "remote: off\n" {
		t.Fatal(got)
	}
	audit := "2026-12-06T10:00:00Z shutdown reason=ttl\n2026-12-06T12:34:56Z shutdown reason=killswitch\n2026-12-06T12:35:00Z login user=shutdown reason=x\n"
	if got := offText([]byte(audit), "/r"); got != "remote: off: the kill switch turned it off at 12:34 (20 wrong passwords; /r/audit.log)\n" {
		t.Fatal(got)
	}
	if got := offText([]byte(audit+"2026-12-06T13:00:00Z shutdown reason=signal\n"), "/r"); got != "remote: off\n" {
		t.Fatal(got)
	}
}

func TestWhoListsTheLoginsStillSignedInSinceTheGatewaysLastStart(t *testing.T) {
	lines := []string{
		"2026-12-06T09:00:00Z login user=gone@x.com sid=00000000",
		"2026-12-06T10:00:00Z start ttl=8h",
		"2026-12-06T10:01:00Z login user=ana@x.com sid=aa11bb22",
		"2026-12-06T10:02:00Z login user=bob@x.com sid=cc33dd44",
		"2026-12-06T10:03:00Z login user=eve@x.com sid=NOTHEX",
		"2026-12-06T10:04:00Z logout user=bob@x.com sid=cc33dd44",
		"2026-12-06T10:05:00Z login user=cy@x.com sid=ee55ff66",
		"2026-12-06T10:06:00Z idle-out user=cy@x.com sid=ee55ff66",
		"2026-12-06T10:07:00Z login user=ana@x.com sid=aa11bb22",
		"2026-12-06T10:08:00Z login user=dan@x.com sid=12345678",
	}
	want := "signed in: 2\n  ana@x.com since 10:07\n  dan@x.com since 10:08\nbrowsers open now: 1\n" +
		"(a browser closed without logging out stays signed in until its idle logout, after 30m)\n"
	if got := whoText(lines, 1, ""); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if got := whoText(nil, 0, "5m"); got != "signed in: none\nbrowsers open now: 0\n" {
		t.Fatal(got)
	}
	if got := whoText(lines[2:3], 1, "5m"); got != "signed in: 1\n  ana@x.com since 10:01\nbrowsers open now: 1\n" {
		t.Fatal(got)
	}
}
