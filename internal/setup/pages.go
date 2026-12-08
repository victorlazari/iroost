package setup

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/victorlazari/iroost/internal/checks"
)

func text(lines ...string) []Line {
	out := make([]Line, len(lines))
	for i, l := range lines {
		out[i] = Line{Plain, l}
	}
	return out
}

func body(parts ...[]Line) []Line {
	var out []Line
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func bold(s string) []Line { return []Line{{Bold, s}} }
func code(s string) []Line { return []Line{{Code, s}} }
func gap() []Line          { return []Line{{}} }

// to is a page whose answer always leads to the same page.
func to(next string) func(Wizard, Answer) (Wizard, *Effect) {
	return func(w Wizard, _ Answer) (Wizard, *Effect) { w.Page = next; return w, nil }
}

// by is a Choice page: each option's own way on.
func by(options ...func(Wizard) (Wizard, *Effect)) func(Wizard, Answer) (Wizard, *Effect) {
	return func(w Wizard, a Answer) (Wizard, *Effect) { return options[a.Choice](w) }
}

func goTo(next string) func(Wizard) (Wizard, *Effect) {
	return func(w Wizard) (Wizard, *Effect) { w.Page = next; return w, nil }
}

func run(e func(Wizard) *Effect) func(Wizard) (Wizard, *Effect) {
	return func(w Wizard) (Wizard, *Effect) { return w, e(w) }
}

var counts = []string{"No", "One", "Two", "Three", "Four"}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// row is a line of the table of step 2: the program and its version, then what it is for.
func row(p checks.Program, optional bool) Line {
	why := p.Why
	if optional && !p.Found {
		why = strings.TrimSpace(why + " (optional)")
	}
	l := Line{OK, fmt.Sprintf("%-19s \t%s", strings.TrimSpace(p.Name+" "+p.Version), why)}
	if !p.Found {
		l.Mark = Missing
	}
	return l
}

func table(f checks.Facts) []Line {
	out := []Line{{OK, f.Computer}}
	for _, p := range f.Helpers {
		out = append(out, row(p, false))
	}
	claude := f.Claude
	claude.Why = "the assistant iroost lists"
	if claude.Found {
		claude.Why = ""
	}
	return append(out, row(claude, true), row(f.GH, true), row(f.Tailscale, true))
}

func optionalMissing(f checks.Facts) int {
	n := 0
	for _, p := range []checks.Program{f.Claude, f.GH, f.Tailscale} {
		if !p.Found {
			n++
		}
	}
	return n
}

// needed lists the helper programs that are missing, each with what it is for.
func needed(f checks.Facts) []Line {
	missing := f.MissingHelpers()
	out := text(fmt.Sprintf("iroost needs %d helper %s not on this computer yet:", len(missing),
		plural(len(missing), "program that is", "programs that are")), "")
	for _, p := range f.Helpers {
		if !p.Found {
			out = append(out, Line{Plain, fmt.Sprintf("    %-7s \t%s", p.Name, p.Why)})
		}
	}
	return append(out, Line{})
}

func lookScreen(w Wizard) Screen {
	f := w.F
	missing := f.MissingHelpers()
	s := Screen{Body: body(bold("Looking at this computer"), gap(), table(f), gap()), Help: text(
		"Setup looked at this computer to see which programs it already has. It changed nothing.",
		"", "OK means the program is here. MISSING means it is not.",
		"iroost needs tmux and git. The others are optional: iroost works without them.")}
	switch {
	case len(missing) == 0:
		last := "Everything iroost needs is here."
		if n := optionalMissing(f); n > 0 {
			last += fmt.Sprintf(" %s optional %s missing; setup comes back to %s later.", counts[n],
				plural(n, "thing is", "things are"), plural(n, "it", "them"))
		}
		s.Body = append(s.Body, Line{Plain, last})
	case f.Installer.Found:
		them, they := plural(len(missing), "it", "them"), plural(len(missing), "It comes", "They come")
		from := "the usual way to add programs on a Mac"
		if f.Installer.Name != "Homebrew" {
			from = "the usual way to add programs on this system. It may ask for your password"
		}
		s.Body = body(s.Body, needed(f), bold("Install "+them+" now?"),
			text(they+" from "+f.Installer.Name+", "+from+". This does not change any of your files. Setup will run:", ""),
			code(f.Installer.Command(missing...)))
		s.Kind, s.Options = Choice, []string{"Yes, install " + them, "No, show me how to do it myself"}
	case f.Installer.Setup != "":
		s.Body = body(s.Body, needed(f), text("Helper programs come from Homebrew, the usual way to add programs on a Mac, "+
			"and Homebrew is not on this computer yet.", ""), bold("Install Homebrew now?"),
			text("It may ask for your password. This does not change any of your files. Setup will run:", ""), code(f.Installer.Setup))
		s.Kind, s.Options = Choice, []string{"Yes, install Homebrew", "No, show me how to do it myself"}
	default:
		s.Body = body(s.Body, needed(f), text("Setup does not know how programs are installed on this system, so this is "+
			"one for you: install "+plural(len(missing), "it", "them")+" the way you usually install programs."))
		s.Kind, s.Options = Choice, []string{"I have installed " + plural(len(missing), "it", "them") + ": check again"}
	}
	return s
}

func lookNext(w Wizard, a Answer) (Wizard, *Effect) {
	missing := w.F.MissingHelpers()
	switch {
	case len(missing) == 0:
		w.Page = afterLook(w)
		return w, nil
	case a.Choice == 1:
		w.Page = "look-how"
		return w, nil
	case w.F.Installer.Found:
		return w, install("install-helpers", "Installing "+strings.Join(missing, " and ")+" ...", w.F.Installer.Command(missing...))
	case w.F.Installer.Setup != "":
		return w, install("install-homebrew", "Installing Homebrew ...", w.F.Installer.Setup)
	}
	return w, detect("look")
}

func howScreen(w Wizard) Screen {
	missing := w.F.MissingHelpers()
	s := Screen{Body: body(bold("How to install the helper programs yourself"), gap(),
		text("Open another terminal window and run:", ""))}
	if w.F.Installer.Setup != "" {
		s.Body = body(s.Body, code(w.F.Installer.Setup), text("", "Then:", ""))
	}
	s.Body = body(s.Body, code(w.F.Installer.Command(missing...)),
		text("", "When that is done, come back here and press Enter. Setup will check this computer again."))
	s.Help = text("These are the same commands setup would have run. Nothing happens here until you press Enter.")
	return s
}

func afterLook(w Wizard) string {
	if !w.F.Claude.Found && !w.A.ClaudeSkipped {
		return "claude"
	}
	return folderPage(w)
}

func folderPage(w Wizard) string {
	if len(w.L.Candidates) == 0 {
		return "folder-type"
	}
	return "folder"
}

func claudeScreen(Wizard) Screen {
	return Screen{Kind: Choice, Options: []string{"Install Claude Code now    (suggested; uses the official installer)",
		"Skip. I use another assistant, or I will install it later."},
		Body: body(text("iroost lists Claude Code sessions, and Claude Code is not on this computer.", ""),
			bold("Install Claude Code now?"), text("This does not change any of your files. Setup will run:", ""), code(checks.ClaudeInstall)),
		Help: text("Claude Code is an AI coding assistant made by Anthropic. iroost shows its sessions in a list.",
			"", "If you use another assistant (agy or opencode), or want to install Claude Code yourself later, choose 2.")}
}

func claudeDone(w Wizard) Screen {
	return Screen{Body: body([]Line{{OK, "Claude Code is installed."}}, gap(),
		text("One thing only you can do: sign in. When setup finishes, type"), code("claude"),
		text("and follow what it says. iroost will work once you have."))}
}

func claudeProblem(w Wizard) Screen {
	return Screen{Kind: Choice, Options: []string{"Try again", "Skip for now"},
		Body: body([]Line{{Problem, "Claude Code did not install."}}, gap(),
			text("What the installer printed says why."))}
}

func skipClaude(w Wizard) (Wizard, *Effect) {
	w.A.ClaudeSkipped = true
	w.Page = folderPage(w)
	return w, nil
}

var folderHelp = text("Your projects folder is the folder that holds the folders of the things you work on.",
	"", "iroost lists a session only when it was started somewhere inside this folder.",
	"You can change it later by running iroost setup again.")

func folderScreen(w Wizard) Screen {
	s := Screen{Kind: Choice, Help: folderHelp, Body: body(bold("Where do you keep your projects?"), gap(),
		text("iroost lists the sessions you start inside this folder."))}
	for _, c := range w.L.Candidates {
		s.Options = append(s.Options, fmt.Sprintf("%s    %d %s inside", c.Path, c.Count, plural(c.Count, "folder", "folders")))
	}
	s.Options = append(s.Options, "Another folder: type its path")
	return s
}

func folderNext(w Wizard, a Answer) (Wizard, *Effect) {
	if a.Choice == len(w.L.Candidates) {
		w.Page = "folder-type"
		return w, nil
	}
	w.A.Folder, w.Page = w.L.Candidates[a.Choice].Path, "name"
	return w, nil
}

func folderType(w Wizard) Screen {
	return Screen{Kind: Text, Field: "Folder", Default: w.A.Folder, Help: folderHelp, Body: body(bold("Where do you keep your projects?"), gap(),
		text("iroost lists the sessions you start inside this folder.", "Type the folder's full path, for example"),
		code(w.L.Home+"/projects"))}
}

// tilde reads a leading ~ as the person's home folder.
func tilde(path, home string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		return home + path[1:]
	}
	return path
}

func folderProblem(w Wizard) Screen {
	s := Screen{Kind: Choice, Help: text("Setup looked for the folder you typed and did not find it.",
		"", "You can type it again, or have setup create an empty folder with that name.")}
	create := "Create " + w.T.Typed
	if w.T.Err != "" {
		s.Body = body([]Line{{Problem, w.T.Err}}, gap(), bold("What would you like to do?"))
		s.Options = []string{"Let me type it again"}
		return s
	}
	s.Body = []Line{{Problem, "There is no folder called " + w.T.Typed}, {}}
	if w.T.Near != "" {
		s.Body = append(s.Body, Line{Bold, "Did you mean " + w.T.Near + "?"})
		s.Options = []string{"Yes, use that", "Let me type it again", create}
		return s
	}
	s.Body = append(s.Body, Line{Bold, "What would you like to do?"})
	s.Options = []string{"Let me type it again", create}
	return s
}

func folderProblemNext(w Wizard, a Answer) (Wizard, *Effect) {
	choice := a.Choice
	if w.T.Near == "" {
		choice++ // no "Yes, use that"
	}
	switch {
	case choice == 0:
		w.A.Folder, w.Page = w.T.Near, "name"
	case choice == 1:
		w.Page = "folder-type"
	default:
		return w, makeFolder(w.T.Typed)
	}
	return w, nil
}

var nameRule = "Use small letters, numbers and dashes, like anas-macbook."

func nameScreen(w Wizard) Screen {
	d := w.A.Name
	if d == "" {
		d = w.L.Host
	}
	return Screen{Kind: Text, Field: "Name", Default: d, Body: body(bold("What should iroost call this computer?"), gap(),
		text("The name shows as a heading above its sessions.", "Use small letters, numbers and dashes.")),
		Help: text("iroost can list sessions from more than one computer. Each computer gets a short name, "+
			"so you can tell them apart in the list.", "", "Press Enter to take the name in the brackets.")}
}

func nameTaken(w Wizard) Screen {
	return Screen{Kind: Choice, Options: []string{"Use that name, with the answers I just gave", "Choose another name"},
		Body: body([]Line{{Problem, `There is already a computer called "` + w.A.Name + `".`}}, gap(), bold("What would you like to do?")),
		Help: text("You may have run setup before. Choosing 1 replaces what iroost knew about that computer with your new answers.")}
}

func summary(rows ...[2]string) []Line {
	var out []Line
	for _, r := range rows {
		out = append(out, Line{Plain, fmt.Sprintf("    %-17s \t%s", r[0], r[1])})
	}
	return out
}

func localConfirm(w Wizard) Screen {
	return Screen{Kind: Choice, Options: []string{"Yes, save it", "No, let me change something"},
		Body: body(bold("Save this computer?"), gap(), summary([2]string{"Name", w.A.Name}, [2]string{"Projects folder", w.A.Folder})),
		Help: text("This is what iroost will remember about this computer. Nothing is saved until you say yes.",
			"", "It is kept in a small file in your home folder, under .config/iroost.")}
}

func sessionsLine(n int) Line {
	switch n {
	case 0:
		return Line{OK, "No sessions are running here yet. That is fine."}
	case 1:
		return Line{OK, "iroost can see 1 session running here right now."}
	}
	return Line{OK, fmt.Sprintf("iroost can see %d sessions running here right now.", n)}
}

func localSaved(w Wizard) Screen {
	return Screen{Body: []Line{{OK, `Saved. This computer is "` + w.A.Name + `".`}, sessionsLine(w.T.Sessions)}}
}

// found is a test's lines in the words of the screen: what is there, what is not.
func found(t TestResult, folder, where string) (lines []Line, missing []string) {
	names := map[string][2]string{
		"tmux":   {"tmux is installed " + where, "tmux is not installed " + where},
		"claude": {"Claude Code is installed " + where, "Claude Code is not installed " + where},
		"repos":  {"The projects folder is " + where, "There is no folder called " + folder + " " + where},
	}
	for _, l := range t.Lines {
		n, ok := names[l.Name]
		switch {
		case !ok:
		case l.Missing:
			lines, missing = append(lines, Line{Problem, n[1]}), append(missing, l.Name)
		default:
			lines = append(lines, Line{OK, n[0]})
		}
	}
	return lines, missing
}

func localProblem(w Wizard) Screen {
	s := Screen{Kind: Choice, Options: []string{"Try again", "Go back and change the answers"},
		Help: text("Setup checks a computer before it saves anything about it, and this check found something wrong.")}
	if w.T.Err != "" {
		s.Body = []Line{{Problem, w.T.Err}}
		return s
	}
	s.Body, _ = found(w.T.Test, w.A.Folder, "here")
	s.Options = append(s.Options, "Save it anyway; I will fix that later")
	return s
}

func githubScreen(Wizard) Screen {
	return Screen{Kind: Choice, Suggested: 1,
		Options: []string{"Yes, connect my GitHub account    (opens your browser to sign in)", "No, or not now    (suggested if you are unsure)"},
		Body: body(bold("Do you use GitHub?"), gap(), text("GitHub is a website where people keep and share code.",
			"If you do, iroost can show your open pull requests under your sessions: which ones passed their checks, which ones need you.")),
		Help: text("A pull request is a change you asked others to look at on GitHub.",
			"", "If you do not know what that is, choose 2. You can connect later by running iroost setup again.")}
}

func githubNext(w Wizard, a Answer) (Wizard, *Effect) {
	switch {
	case a.Choice == 1:
		w.Page = "other"
	case w.F.GH.Found:
		return w, signIn(checks.GitHubSignIn)
	case w.F.Installer.Found:
		w.Page = "github-install"
	default:
		w.T.Err = "GitHub's own tool, gh, is not on this computer, and setup does not know how to install programs here."
		w.Page = "github-problem"
	}
	return w, nil
}

func githubInstall(w Wizard) Screen {
	return Screen{Kind: Choice, Options: []string{"Yes, do both", "No, skip GitHub for now"},
		Body: body(text("To connect, setup needs one more helper program: gh, GitHub's own tool. "+
			"This does not change any of your files. Setup will run:", ""), code(w.F.Installer.Command("gh")),
			text("", "Then it runs this, which opens your browser to sign in:", ""), code(checks.GitHubSignIn)),
		Help: text("gh is the program GitHub makes for talking to GitHub from a terminal. iroost asks it for your pull requests.")}
}

func githubDone(w Wizard) Screen {
	return Screen{Body: []Line{{OK, fmt.Sprintf("Connected as %s. %d open pull %s.", w.A.GitHub, w.L.PRs, plural(w.L.PRs, "request", "requests"))}},
		Help: text("iroost found your GitHub account on this computer, so there is nothing to ask.")}
}

func githubProblem(w Wizard) Screen {
	s := Screen{Kind: Choice, Options: []string{"Try again", "Skip for now"}, Body: []Line{{Problem, "GitHub did not confirm the sign-in."}}}
	if w.T.Err != "" {
		s.Body, s.Options = []Line{{Problem, w.T.Err}}, []string{"Skip for now"}
	}
	return s
}

func githubRetry(w Wizard) (Wizard, *Effect) {
	if w.T.Err != "" {
		w.Page, w.T.Err = "other", ""
		return w, nil
	}
	if !w.F.GH.Found {
		return w, signIn(w.F.Installer.Command("gh") + " && " + checks.GitHubSignIn)
	}
	return w, signIn(checks.GitHubSignIn)
}

func githubPage(w Wizard) Wizard {
	switch w.F.GitHub.Via {
	case "hidden":
		w.Page = "other"
	case "gh", "gh-without-token":
		w.A.GitHub, w.Page = w.F.GitHub.Login, "github-done"
	default:
		w.Page = "github"
	}
	return w
}

func otherScreen(w Wizard) Screen {
	return Screen{Kind: Choice, Options: []string{"No, only this one", "Yes, add another computer"},
		Body: bold("Do you also run sessions on another computer, such as a server?"),
		Help: text("iroost can list the sessions of other computers next to this one's.",
			"", "It reaches them with SSH, the usual way to connect to another computer safely. If you have never done that, choose 1.")}
}

func otherNext(w Wizard, a Answer) (Wizard, *Effect) {
	switch {
	case a.Choice == 0:
		w.Page = "extras"
	case !w.L.SSH:
		w.T.Info = "The program that connects to other computers, ssh, is not on this computer."
	default:
		w.Page = "other-address"
	}
	return w, nil
}

var address = regexp.MustCompile(`^[^@\s]+@[^@\s]+$`)

func otherAddress(w Wizard) Screen {
	return Screen{Kind: Text, Field: "Address", Default: w.A.Other.Address, Body: body(bold("What is the other computer's address?"), gap(),
		text("It looks like a name and a machine, with an @ in the middle:"), code("ubuntu@203.0.113.10"),
		text("The first part is your user name there.")),
		Help: text("This is what you type after ssh when you connect to that computer.",
			"", "iroost connects with SSH, the usual way to reach another computer safely. It never asks for a password.")}
}

func otherAddressNext(w Wizard, a Answer) (Wizard, *Effect) {
	if !address.MatchString(a.Text) {
		w.T.Info = "An address has one @ in the middle, like ubuntu@203.0.113.10."
		return w, nil
	}
	w.A.Other.Address, w.Page = a.Text, "other-key"
	return w, nil
}

func otherKey(Wizard) Screen {
	return Screen{Kind: Choice, Options: []string{"No, it connects without one", "Yes: type the path to the file"},
		Body: body(bold("Do you use a key file to connect to it?"), gap(),
			text("A key file is a small file, usually in the .ssh folder in your home folder, that lets you connect without typing a password.",
				"iroost only needs to know where the file is. It never reads or copies it.")),
		Help: text("If you connect with a command like ssh -i some-file ..., that file is the key file.",
			"", "If you just type ssh and the address, choose 1.")}
}

func otherKeyPath(w Wizard) Screen {
	return Screen{Kind: Text, Field: "Key file", Default: w.A.Other.Key, Body: body(bold("Where is the key file?"), gap(),
		text("Type its full path, for example"), code(w.L.Home+"/.ssh/id_ed25519"),
		text("iroost only remembers where the file is. It never reads or copies it.")),
		Help: text("The key file stays where it is. iroost passes its path to SSH when it connects.")}
}

func otherFolder(w Wizard) Screen {
	return Screen{Kind: Text, Field: "Folder", Default: w.A.Other.Folder, Body: body(bold("Where do you keep your projects on that computer?"), gap(),
		text("iroost lists the sessions you start inside this folder.", "Type the folder's path there, for example"), code("~/projects")),
		Help: text("This is a folder on the other computer, not on this one. A path that starts with ~ means your home folder there.")}
}

var notNameChars = regexp.MustCompile(`[^a-z0-9-]+`)

// asName makes a profile name out of a computer's own name.
func asName(s string) string {
	return strings.Trim(notNameChars.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

func otherName(w Wizard) Screen {
	d := w.A.Other.Name
	if d == "" {
		_, host, _ := strings.Cut(w.A.Other.Address, "@")
		d = asName(host)
	}
	return Screen{Kind: Text, Field: "Name", Default: d, Body: body(bold("What should iroost call that computer?"), gap(),
		text("The name shows as a heading above its sessions.", "Use small letters, numbers and dashes.")),
		Help: text("A short name for the other computer, so you can tell it apart from this one in the list.")}
}

func otherConfirm(w Wizard) Screen {
	o := w.A.Other
	key := o.Key
	if key == "" {
		key = "none"
	}
	return Screen{Kind: Choice, Options: []string{"Yes, try to connect", "No, let me change something"},
		Body: body(bold("Add this computer?"), gap(), summary([2]string{"Name", o.Name}, [2]string{"Address", o.Address},
			[2]string{"Key file", key}, [2]string{"Projects folder", o.Folder}), gap(),
			text("Setup will try to connect before it saves anything.")),
		Help: text("Setup connects to the other computer once and looks for what iroost needs there. Nothing is saved until that works, or you say to save it anyway.")}
}

func host(address string) string {
	_, h, _ := strings.Cut(address, "@")
	return h
}

func trying(w Wizard) []Line { return body(bold("Trying to reach "+w.A.Other.Address+" ..."), gap()) }

func otherHostKey(w Wizard) Screen {
	return Screen{Kind: Choice, Suggested: 1, Options: []string{"It is the right computer: remember it", "I am not sure: stop here"},
		Body: body(bold("This is the first time this computer talks to "+host(w.A.Other.Address)+"."), gap(),
			text("It identifies itself with this fingerprint:"), code(w.T.Fingerprint),
			text("If someone gave you a fingerprint for it, compare them.", "",
				"If you say yes, setup adds 1 line to this file, so the two computers know each other next time:"),
			code(w.L.Home+"/.ssh/known_hosts")),
		Help: text("A fingerprint is a short code that only that computer has. It is how this computer makes sure it is "+
			"talking to the right one, and not to someone pretending to be it.",
			"", "If nobody gave you a fingerprint and it is your own computer on your own network, it is usually fine to say yes.")}
}

func otherUnreachable(w Wizard) Screen {
	why := w.T.Err
	if why == "" {
		why = "Could not connect."
		if w.T.Test.Why != "" {
			why += " It said: " + w.T.Test.Why
		}
	}
	return Screen{Kind: Choice, Options: []string{"Try again", "Go back and change the address", "Skip this computer for now"},
		Body: body(trying(w), []Line{{Problem, why}}, gap(),
			text("Check the address, that the other computer is switched on, and the key file.")),
		Help: text("This computer tried to connect to the other one and got no answer, or was refused.")}
}

func otherMissing(w Wizard) Screen {
	lines, _ := found(w.T.Test, w.A.Other.Folder, "there")
	return Screen{Kind: Choice, Options: []string{"Show me what to run on that computer", "Save it anyway; I will install it later", "Go back"},
		Body: body(trying(w), []Line{{OK, "Connected"}}, lines),
		Help: text("The connection works, but something iroost needs is not on the other computer yet.")}
}

var remedies = map[string]func(folder string) []Line{
	"tmux": func(string) []Line {
		return body(text("tmux, with that system's own installer. On Ubuntu or Debian:"), code("sudo apt-get install -y tmux"))
	},
	"claude": func(string) []Line {
		return body(text("Claude Code, with its official installer:"), code(checks.ClaudeInstall))
	},
	"repos": func(folder string) []Line { return body(text("The projects folder:"), code("mkdir -p "+folder)) },
}

func otherCommand(w Wizard) Screen {
	_, missing := found(w.T.Test, w.A.Other.Folder, "there")
	s := Screen{Body: body(bold("Run this on the other computer"), gap(), text("Connect to it the way you usually do, then run:"))}
	for _, name := range missing {
		s.Body = body(s.Body, gap(), remedies[name](w.A.Other.Folder))
	}
	s.Body = body(s.Body, gap(), text("When that is done, come back here and press Enter. Setup will try to connect again."))
	return s
}

func otherSaved(w Wizard) Screen {
	return Screen{Body: []Line{{OK, "Connected"}, {OK, `Saved. iroost now lists the sessions on "` + w.A.Other.Name + `".`}}}
}

func otherStopped(Wizard) Screen {
	return Screen{Body: text("That computer was not added. Nothing was saved or changed.", "",
		"You can add it later: run iroost setup again.")}
}

var extraLabels = []string{"A sound when a session needs you", "Start iroost when I open my terminal", "Small pictures next to each session"}

// extraTicks are step 8's boxes, as last answered or as things are now. Without a startup file setup knows, the
// second box is not offered.
func extraTicks(w Wizard) []Tick {
	e := w.L.Extras
	if w.A.Extras != nil {
		e = *w.A.Extras
	}
	ticks := []Tick{{extraLabels[0], e.Sound}, {extraLabels[1], e.Start}, {extraLabels[2], e.Pictures}}
	if w.L.RC == "" {
		return []Tick{ticks[0], ticks[2]}
	}
	return ticks
}

func extrasScreen(w Wizard) Screen {
	ticks := extraTicks(w)
	return Screen{Kind: Ticks, Ticks: ticks,
		Body: bold(counts[len(ticks)] + " small things. Each is optional and can be changed later."),
		Help: text("A tick, [x], means yes. An empty box, [ ], means no.",
			"", "The sound plays when a session has finished or has a question for you.",
			"The pictures are a small Pokémon next to each session, so you can tell sessions apart at a glance.")}
}

func extrasNext(w Wizard, _ Answer) (Wizard, *Effect) {
	ticks := extraTicks(w)
	for i := range w.T.Ticks {
		ticks[i].On = w.T.Ticks[i]
	}
	w.T.Ticks = nil
	e := Extras{Sound: ticks[0].On, Pictures: ticks[len(ticks)-1].On}
	if len(ticks) == 3 {
		e.Start = ticks[1].On
	}
	w.A.Extras = &e
	if e.Start != (w.L.HookLines > 0) {
		w.Page = "hook"
		return w, nil
	}
	return w, applyExtras(false)
}

func hookScreen(w Wizard) Screen {
	if w.L.HookLines > 0 {
		return Screen{Kind: Choice, Suggested: 1, Options: []string{"Yes, remove them", "No, leave my file alone"},
			Body: body(bold(fmt.Sprintf(`You unticked "%s". To do that, setup removes the %d lines marked "iroost" from this file:`,
				extraLabels[1], w.L.HookLines)), code(w.L.RC), text("Every other line of the file stays as it is.")),
			Help: hookHelp}
	}
	return Screen{Kind: Choice, Suggested: 1, Options: []string{"Yes, add them", "No, leave my file alone"},
		Body: body(bold(fmt.Sprintf("To do that, setup adds %d lines to this file:", strings.Count(hookBlock, "\n"))), code(w.L.RC),
			text(`The lines are marked "iroost", and "iroost setup --undo" removes them.`)),
		Help: hookHelp}
}

var hookHelp = text("This file is yours: your terminal reads it every time it opens. Setup never changes it without asking.",
	"", "The lines put iroost where your terminal finds it, add a few short commands that start a session, and open iroost in the first terminal window you open.")

func phoneScreen(Wizard) Screen {
	return Screen{Body: body(bold("Use iroost from your phone"), gap(),
		text("This computer has Tailscale, a private network between your own devices. With it, iroost can open in your phone's browser.",
			"", "When you want that, type"), code("iroost remote on"),
		text("It prints a private address and a password. Nothing is switched on now.")),
		Help: text("Tailscale connects your own devices to each other, and to nobody else. iroost uses it so that only you can open iroost from your phone.")}
}

func mark(on bool) Mark {
	if on {
		return Yes
	}
	return No
}

func doneScreen(w Wizard) Screen {
	a := w.A
	e := Extras{}
	if a.Extras != nil {
		e = *a.Extras
	}
	lines := []Line{{mark(a.LocalSaved), "This computer: " + a.Name + ", projects in " + a.Folder}}
	if !a.LocalSaved {
		lines[0].Text = "This computer: not saved (run iroost setup again)"
	}
	if a.GitHub != "" {
		lines = append(lines, Line{Yes, "GitHub: " + a.GitHub})
	} else {
		lines = append(lines, Line{No, "GitHub: not connected (connect later: iroost setup)"})
	}
	lines = append(lines, Line{mark(e.Sound), "A sound when a session needs you"})
	if w.L.RC != "" {
		lines = append(lines, Line{mark(w.L.HookLines > 0), "iroost starts when you open your terminal"})
	}
	lines = append(lines, Line{mark(e.Pictures), "Small pictures next to each session"})
	if a.Other.Saved {
		lines = append(lines, Line{Yes, "Other computers: " + a.Other.Name})
	} else {
		lines = append(lines, Line{No, "Other computers: none (add one later: iroost setup)"})
	}
	s := Screen{Kind: Choice, Options: []string{"Open it now", "Finish"}, Body: body(bold("iroost is ready."), gap(), lines, gap())}
	if a.ClaudeNew {
		s.Body = body(s.Body, text("Remember to sign in to Claude Code: type claude and follow what it says.", ""))
	}
	if !w.F.TailscaleOn {
		s.Body = body(s.Body, text("To use iroost from your phone one day, see: iroost help (iroost remote).", ""))
	}
	s.Body = body(s.Body, text("To open it, type:", ""), code("iroost open"))
	s.Help = text("Setup is finished. A line with ✓ is on; a line with – is off or was skipped.",
		"", "Run iroost setup again at any time to change an answer.")
	return s
}

var pages map[string]page

func init() {
	pages = map[string]page{
		"welcome": {step: 1, next: func(w Wizard, _ Answer) (Wizard, *Effect) { return w, detect("look") },
			screen: func(Wizard) Screen {
				return Screen{Body: body(bold("iroost setup"), gap(),
					text("iroost shows all your AI coding sessions in one list, so you can see which one is working and which one is waiting for you.",
						"", "Setup takes about 3 minutes. It asks a few questions, one at a time.",
						"Nothing is installed or changed until you say yes.")),
					Help: text("This is the start of setup. Press Enter to begin.",
						"", "You can stop at any time with q. Setup remembers where you were, and picks up there next time.")}
			}},
		"look":     {step: 2, screen: lookScreen, next: lookNext},
		"look-how": {step: 2, resume: "look", screen: howScreen, next: func(w Wizard, _ Answer) (Wizard, *Effect) { return w, detect("look") }},

		"claude": {step: 3, screen: claudeScreen, next: by(run(func(Wizard) *Effect { return installClaude() }), skipClaude)},
		"claude-done": {step: 3, resume: "folder", screen: claudeDone,
			next: func(w Wizard, _ Answer) (Wizard, *Effect) { w.Page = folderPage(w); return w, nil }},
		"claude-problem": {step: 3, resume: "claude", screen: claudeProblem,
			next: by(run(func(Wizard) *Effect { return installClaude() }), skipClaude)},

		"folder": {step: 4, screen: folderScreen, next: folderNext},
		"folder-type": {step: 4, resume: "folder", screen: folderType, next: func(w Wizard, a Answer) (Wizard, *Effect) {
			folder := tilde(a.Text, w.L.Home)
			if !strings.HasPrefix(folder, "/") {
				w.T.Info = "Type the folder's full path: it starts with / or with ~"
				return w, nil
			}
			return w, checkFolder(folder)
		}},
		"folder-problem": {step: 4, resume: "folder", screen: folderProblem, next: folderProblemNext},

		"name": {step: 5, screen: nameScreen, next: func(w Wizard, a Answer) (Wizard, *Effect) { return w, checkName(a.Text, false) }},
		"name-taken": {step: 5, resume: "name", screen: nameTaken, next: by(goTo("local-confirm"),
			func(w Wizard) (Wizard, *Effect) { w.A.Name, w.Page = "", "name"; return w, nil })},
		"local-confirm": {step: 5, resume: "name", screen: localConfirm, next: by(run(func(Wizard) *Effect { return saveLocal(false) }),
			goTo("folder"))},
		"local-problem": {step: 5, resume: "name", screen: localProblem, next: by(run(func(Wizard) *Effect { return saveLocal(false) }),
			goTo("folder"), run(func(Wizard) *Effect { return saveLocal(true) }))},
		"local-saved": {step: 5, resume: "github", screen: localSaved,
			next: func(w Wizard, _ Answer) (Wizard, *Effect) { return githubPage(w), nil }},

		"github":         {step: 6, screen: githubScreen, next: githubNext},
		"github-install": {step: 6, resume: "github", screen: githubInstall, next: by(githubRetry, goTo("other"))},
		"github-done":    {step: 6, resume: "other", screen: githubDone, next: to("other")},
		"github-problem": {step: 6, resume: "github", screen: githubProblem, next: func(w Wizard, a Answer) (Wizard, *Effect) {
			if a.Choice == 1 {
				w.Page = "other"
				return w, nil
			}
			return githubRetry(w)
		}},

		"other":         {step: 7, screen: otherScreen, next: otherNext},
		"other-address": {step: 7, resume: "other", screen: otherAddress, next: otherAddressNext},
		"other-key": {step: 7, resume: "other", screen: otherKey, next: by(
			func(w Wizard) (Wizard, *Effect) { w.A.Other.Key, w.Page = "", "other-folder"; return w, nil }, goTo("other-key-path"))},
		"other-key-path": {step: 7, resume: "other", screen: otherKeyPath, next: func(w Wizard, a Answer) (Wizard, *Effect) {
			return w, checkKey(tilde(a.Text, w.L.Home))
		}},
		"other-folder": {step: 7, resume: "other", screen: otherFolder, next: func(w Wizard, a Answer) (Wizard, *Effect) {
			w.A.Other.Folder, w.Page = a.Text, "other-name"
			return w, nil
		}},
		"other-name": {step: 7, resume: "other", screen: otherName,
			next: func(w Wizard, a Answer) (Wizard, *Effect) { return w, checkName(a.Text, true) }},
		"other-confirm": {step: 7, resume: "other", screen: otherConfirm,
			next: by(run(func(w Wizard) *Effect { return testOther(w, false, false) }), goTo("other-address"))},
		"other-hostkey": {step: 7, resume: "other", screen: otherHostKey,
			next: by(run(func(w Wizard) *Effect { return testOther(w, true, false) }), goTo("other-stopped"))},
		"other-unreachable": {step: 7, resume: "other", screen: otherUnreachable,
			next: by(run(func(w Wizard) *Effect { return testOther(w, false, false) }), goTo("other-address"), goTo("other-stopped"))},
		"other-missing": {step: 7, resume: "other", screen: otherMissing,
			next: by(goTo("other-command"), run(func(w Wizard) *Effect { return testOther(w, false, true) }), goTo("other-address"))},
		"other-command": {step: 7, resume: "other", screen: otherCommand,
			next: func(w Wizard, _ Answer) (Wizard, *Effect) { return w, testOther(w, false, false) }},
		"other-saved":   {step: 7, resume: "extras", screen: otherSaved, next: to("extras")},
		"other-stopped": {step: 7, resume: "extras", screen: otherStopped, next: to("extras")},

		"extras": {step: 8, screen: extrasScreen, next: extrasNext},
		"hook": {step: 8, resume: "extras", screen: hookScreen,
			next: by(run(func(Wizard) *Effect { return applyExtras(true) }), run(func(Wizard) *Effect { return applyExtras(false) }))},
		"phone": {step: 8, resume: "done", screen: phoneScreen, next: to("done")},

		"done":     {step: 9, screen: doneScreen, next: by(goTo("end-open"), goTo("end"))},
		"end":      {step: 9, resume: "done", screen: doneScreen, next: to("end")},
		"end-open": {step: 9, resume: "done", screen: doneScreen, next: to("end-open")},
	}
}
