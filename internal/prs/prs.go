// Package prs lists the open pull requests of the GitHub account on this computer: the one gh is signed in to, or,
// without gh, the one this computer's SSH key belongs to (its public PRs only). The list is cached in the state
// folder in the zsh tool's format, so its menus keep reading it.
package prs

import (
	"path"
	"strings"
	"time"
)

// PR is one open pull request.
type PR struct {
	Repo    string // owner/name
	Number  string
	Title   string
	URL     string
	Draft   bool
	Branch  string
	Review  string // GitHub's reviewDecision
	Checks  string // the latest commit's status roll-up
	Updated string // GitHub's time, UTC
}

// RepoName is the repository's name without its owner.
func (p PR) RepoName() string { return path.Base(p.Repo) }

// Age is how long ago the PR was updated; an unreadable time counts as now.
func (p PR) Age(now time.Time) time.Duration {
	t, err := time.Parse("2006-01-02T15:04:05Z", p.Updated)
	if err != nil {
		return 0
	}
	return now.Sub(t)
}

// Tone is how a status reads: the renderer gives each a color.
type Tone int

const (
	Dim Tone = iota
	Good
	Pending
	Bad
)

// Status is a PR's one mark and the words beside it.
type Status struct {
	Glyph string
	Words string
	Tone  Tone
}

// Status sums up the draft flag, the latest commit's checks and the review, worst first.
func (p PR) Status() Status {
	if st, ok := p.blocked(); ok {
		return st
	}
	if st, ok := p.pending(); ok {
		return st
	}
	if p.Checks == "SUCCESS" {
		words := "checks passed"
		if p.Review == "APPROVED" {
			words += " · approved"
		}
		return Status{"✓", words, Good}
	}
	return Status{"·", strings.ReplaceAll(strings.ToLower(p.Review), "_", " "), Dim}
}

// blocked: a draft, failed checks or changes asked for. Nothing merges until its author acts.
func (p PR) blocked() (Status, bool) {
	switch {
	case p.Draft:
		return Status{"◌", "draft", Dim}, true
	case p.Checks == "FAILURE" || p.Checks == "ERROR":
		return Status{"✗", "checks failed", Bad}, true
	case p.Review == "CHANGES_REQUESTED":
		return Status{"✗", "changes requested", Bad}, true
	}
	return Status{}, false
}

// pending: checks still running, or a review still owed.
func (p PR) pending() (Status, bool) {
	switch {
	case p.Checks == "PENDING" || p.Checks == "EXPECTED":
		return Status{"⧗", "checks running", Pending}, true
	case p.Review == "REVIEW_REQUIRED":
		return Status{"⧗", "review required", Pending}, true
	}
	return Status{}, false
}

// List is an account's open pull requests, newest first.
type List struct {
	Login  string
	Source string // gh or ssh
	PRs    []PR
}

const us = "\x1f"

// Parse reads the cached list: LOGIN<us>SOURCE on the first line, then one record per PR. Anything else (an empty
// file, an error body) is not a list.
func Parse(text string) (List, bool) {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	login, source, ok := strings.Cut(lines[0], us)
	if !ok || login == "" || (source != "gh" && source != "ssh") {
		return List{}, false
	}
	l := List{Login: login, Source: source}
	for _, line := range lines[1:] {
		if line == "" {
			continue
		}
		f := make([]string, 9)
		copy(f, strings.Split(line, us))
		l.PRs = append(l.PRs, PR{Repo: f[0], Number: f[1], Title: f[2], URL: f[3], Draft: f[4] == "true", Branch: f[5],
			Review: f[6], Checks: f[7], Updated: f[8]})
	}
	return l, true
}

// Encode writes the list in the cache's format.
func (l List) Encode() string {
	var b strings.Builder
	b.WriteString(l.Login + us + l.Source + "\n")
	for _, p := range l.PRs {
		draft := "false"
		if p.Draft {
			draft = "true"
		}
		b.WriteString(strings.Join([]string{p.Repo, p.Number, p.Title, p.URL, draft, p.Branch, p.Review, p.Checks, p.Updated}, us) + "\n")
	}
	return b.String()
}
