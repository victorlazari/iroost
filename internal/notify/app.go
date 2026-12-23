// The app that makes a notification clickable on a Mac. iroost compiles it on the person's computer from
// applet.applescript, with the tools macOS ships (osacompile, plutil, codesign). It posts what it reads as JSON on
// its input, and on a click runs the argv that notification carries.

package notify

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/victorlazari/iroost/internal/check"
	"github.com/victorlazari/iroost/internal/cli"
)

var bundleID = "io.github.victorlazari.iroost" // a var: the real-build test uses another

//go:embed applet.applescript
var appletSource string

//go:embed iroost.icns
var icon []byte

//go:embed iroost.png
var picture []byte // the icon for notify-send

const lsregister = "/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister"

type appState int

const (
	appNone   appState = iota // no app
	appBroken                 // the applet cannot run, or the seal does not hold
	appStale                  // built by another iroost, clicked or not
	appMade                   // made, never clicked
	appReady
)

func appDir(e *cli.Env) string     { return filepath.Join(e.Paths.Config, "notifier") }
func appPath(e *cli.Env) string    { return filepath.Join(appDir(e), "iroost.app") }
func appletPath(e *cli.Env) string { return filepath.Join(appPath(e), "Contents", "MacOS", "applet") }

// clickedMark is there once a click on a notification of the app has been seen.
func clickedMark(e *cli.Env) string { return filepath.Join(appDir(e), "clicked") }

// stamp names what this iroost would build.
func stamp() string {
	h := sha256.New()
	for _, part := range [][]byte{[]byte(appletSource), icon, []byte(bundleID)} {
		fmt.Fprintf(h, "%d\n", len(part))
		h.Write(part)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// build makes the app in CONFIG/notifier/new, then moves it into place: a step that fails leaves the old app as it
// was. The clicked mark is kept.
func build(e *cli.Env) error {
	fresh := filepath.Join(appDir(e), "new")
	if err := os.RemoveAll(fresh); err != nil {
		return err
	}
	if err := os.MkdirAll(fresh, 0o700); err != nil {
		return err
	}
	defer os.RemoveAll(fresh)
	app := filepath.Join(fresh, "iroost.app")
	if err := host.Do(appletSource, "osacompile", "-s", "-o", app); err != nil {
		return err
	}
	resources := filepath.Join(app, "Contents", "Resources")
	if err := os.MkdirAll(resources, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(resources, "iroost.icns"), icon, 0o644); err != nil {
		return err
	}
	for _, name := range []string{"Assets.car", "applet.icns"} { // either would win over the icon
		if err := os.Remove(filepath.Join(resources, name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	plist := filepath.Join(app, "Contents", "Info.plist")
	for _, change := range [][]string{
		{"-replace", "CFBundleIdentifier", "-string", bundleID},
		{"-replace", "CFBundleName", "-string", "iroost"},
		{"-replace", "LSUIElement", "-bool", "true"},
		{"-replace", "CFBundleIconFile", "-string", "iroost"},
		{"-remove", "CFBundleIconName"},
	} {
		if err := host.Do("", append(append([]string{"plutil"}, change...), plist)...); err != nil {
			return err
		}
	}
	// The seal comes last: any later change to the bundle breaks it.
	if err := host.Do("", "codesign", "--force", "--sign", "-", app); err != nil {
		return err
	}
	if err := os.RemoveAll(appPath(e)); err != nil {
		return err
	}
	if err := os.Rename(app, appPath(e)); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(appDir(e), "built"), []byte(stamp()), 0o600)
}

func there(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// state is what the doctor reports. It runs codesign, so posting an alert does not ask it.
func state(e *cli.Env) appState {
	switch built, _ := os.ReadFile(filepath.Join(appDir(e), "built")); {
	case !there(appPath(e)):
		return appNone
	case !runs(e):
		return appBroken
	case string(built) != stamp():
		return appStale
	case !there(clickedMark(e)):
		return appMade
	}
	return appReady
}

// runs reports whether the app can be started: its applet is executable and its seal holds.
func runs(e *cli.Env) bool {
	info, err := os.Stat(appletPath(e))
	return err == nil && info.Mode()&0o111 != 0 && host.Readable(appletPath(e)) &&
		host.Do("", "codesign", "--verify", "--strict", appPath(e)) == nil
}

// The keys an app built by an older iroost still reads: add keys, never rename them.
type request struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Body     string `json:"body"`
	ID       string `json:"id"`
	Click    *click `json:"click,omitempty"`
}

type click struct {
	Argv []string          `json:"argv"`
	Env  map[string]string `json:"env"`
}

// clickLimit is the size the system documents for what a notification carries, rounded down.
const clickLimit = 900

// payload is what the app reads on its input. A click too big to carry loses its words, so it only brings the panel
// forward; one still too big is left out, never the notification.
func payload(e *cli.Env, n note) (string, error) {
	req := request{Title: n.title, Subtitle: n.subtitle, Body: n.body, ID: n.group}
	if n.click != nil {
		// launchd starts the app with none of this.
		env := map[string]string{"IROOST_CONFIG": e.Paths.Config, "XDG_CACHE_HOME": filepath.Dir(e.Paths.State)}
		if socket := e.Getenv("IROOST_TMUX_SOCKET"); socket != "" {
			env["IROOST_TMUX_SOCKET"] = socket
		}
		for _, words := range [][]string{n.click, nil} {
			c := &click{Argv: append([]string{e.Self, "_clicked"}, words...), Env: env}
			b, err := json.Marshal(c)
			if err != nil {
				return "", err
			}
			if len(b) <= clickLimit {
				req.Click = c
				break
			}
		}
	}
	b, err := json.Marshal(req)
	return string(b), err
}

// linuxIcon is the icon's file for notify-send, written when it is not there; empty when it cannot be.
func linuxIcon(e *cli.Env) string {
	path := filepath.Join(e.Paths.State, "notify-icon.png")
	if info, err := os.Stat(path); err == nil && info.Size() == int64(len(picture)) {
		return path
	}
	if os.MkdirAll(e.Paths.State, 0o700) != nil || os.WriteFile(path, picture, 0o600) != nil {
		return ""
	}
	return path
}

// fix is what the doctor offers: make the app (or make it again) and send the notification to click.
func fix(e *cli.Env, what string) *check.Fix {
	app, fresh := appPath(e), filepath.Join(appDir(e), "new")
	made := filepath.Join(fresh, "iroost.app")
	return &check.Fix{
		What: what,
		Shows: []string{
			"empty " + fresh + ", to build in",
			"osacompile -s -o " + made + "  (the script built into iroost)",
			"write iroost.icns into its Contents/Resources, and remove Assets.car and applet.icns there",
			"plutil, five changes to its Info.plist: identifier " + bundleID + ", name, icon, no Dock icon",
			"codesign --force --sign - " + made,
			"replace " + app + " with it, remove " + fresh + ", and write " + filepath.Join(appDir(e), "built"),
			"lsregister -f " + app,
			"then one test notification: macOS asks once whether iroost may show notifications",
		},
		Do: func(_ context.Context, out io.Writer) error {
			if err := build(e); err != nil {
				return err
			}
			// It only tells macOS about the app sooner; the post below registers it too.
			_ = host.Do("", lsregister, "-f", app)
			test := note{title: "iroost: click me", body: "A click here turns on clickable notifications.",
				group: "iroost-test", click: []string{"--test"}}
			if err := viaApp(e, test); err != nil {
				return fmt.Errorf("the app is made, but its test notification could not be posted: %w", err)
			}
			fmt.Fprintln(out, "  Choose Allow when macOS asks.")
			fmt.Fprintln(out, `  Then click the notification named "iroost: click me".`)
			return nil
		},
	}
}
