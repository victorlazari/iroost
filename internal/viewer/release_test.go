package viewer

import (
	"os"
	"reflect"
	"syscall"
	"testing"
)

func TestReleaseEndsOnlyWhatThisPanelsViewerRuns(t *testing.T) {
	release := func(vpid string, ps []Process, err error) (killed []int, retry bool) {
		f := Files{State: t.TempDir(), ID: "7"}
		if vpid != "" {
			f.write("vpid", vpid)
		}
		f.Release(ps, func(pid int, sig syscall.Signal) error {
			if sig != syscall.SIGTERM {
				t.Errorf("signal %v", sig)
			}
			killed = append(killed, pid)
			return err
		})
		_, statErr := os.Stat(f.path("retry"))
		return killed, statErr == nil
	}
	child := Process{41, 40, "ssh -t host"}
	for name, command := range map[string]string{
		"this install": "/opt/iroost _viewer 7",
		// An upgrade moves the program while the viewer it started goes on running.
		"another path of the program": "/opt/homebrew/Cellar/iroost/2.4.0/bin/iroost _viewer 7",
	} {
		// The viewer is told why its child ended: that is not the person leaving the session.
		killed, retry := release("40", []Process{{40, 1, command}, child, {42, 1, "x"}}, nil)
		if !reflect.DeepEqual(killed, []int{41}) || !retry {
			t.Errorf("%s: killed %v, retry %v", name, killed, retry)
		}
	}
	for name, c := range map[string]struct {
		vpid string
		ps   []Process
	}{
		"a reused pid":           {"40", []Process{{40, 1, "vim notes"}, child}},
		"another panel's viewer": {"40", []Process{{40, 1, "/opt/iroost _viewer 8"}, child}},
		"an ID it begins with":   {"40", []Process{{40, 1, "/opt/iroost _viewer 77"}, child}},
		"more after the ID":      {"40", []Process{{40, 1, "vim _viewer 7 notes"}, child}},
		"a panel":                {"40", []Process{{40, 1, "/opt/iroost _panel 7"}, child}},
		"no child":               {"40", []Process{{40, 1, "/opt/iroost _viewer 7"}}},
		"pid 0":                  {"0", []Process{{0, 0, "/opt/iroost _viewer 7"}, {41, 0, "x"}}},
		"pid 1":                  {"1", []Process{{1, 0, "/opt/iroost _viewer 7"}, {41, 1, "x"}}},
		"no vpid":                {"", []Process{{40, 1, "/opt/iroost _viewer 7"}, child}},
	} {
		if killed, retry := release(c.vpid, c.ps, nil); len(killed) != 0 || retry {
			t.Errorf("%s: killed %v, retry %v", name, killed, retry)
		}
	}
	// The child was gone by the time it was signalled: a note left behind would swallow a later Ctrl-b d.
	if _, retry := release("40", []Process{{40, 1, "/opt/iroost _viewer 7"}, child}, syscall.ESRCH); retry {
		t.Error("nothing was ended, and the note stayed")
	}
}

func TestProcessesAreReadWithTheirWholeCommandLine(t *testing.T) {
	got := ParseProcesses("    1     0 /sbin/launchd\n  812   1 /x/iroost _viewer 77\nbad line\n")
	if !reflect.DeepEqual(got, []Process{{1, 0, "/sbin/launchd"}, {812, 1, "/x/iroost _viewer 77"}}) {
		t.Fatalf("%v", got)
	}
	for _, p := range Processes() {
		if p.PID == os.Getpid() {
			return
		}
	}
	t.Fatal("this process is not listed")
}
