package prs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// gh follows the pages by $endCursor and pageInfo, running ghJQ on each.
const ghQuery = `query($endCursor: String) { viewer { login }
      search(query: "is:pr is:open author:@me sort:updated-desc", type: ISSUE, first: 50, after: $endCursor) {
        pageInfo { hasNextPage endCursor }
        nodes { ... on PullRequest {
          number title url isDraft updatedAt headRefName reviewDecision repository { nameWithOwner }
          commits(last: 1) { nodes { commit { statusCheckRollup { state } } } } } } } }`

const ghJQ = `
      "\(.data.viewer.login)\u001fgh",
      (.data.search.nodes[] | [.repository.nameWithOwner, (.number | tostring), .title, .url, (.isDraft | tostring),
        .headRefName, (.reviewDecision // ""), (.commits.nodes[0].commit.statusCheckRollup.state // ""), .updatedAt]
        | join("\u001f"))`

// Fetcher asks GitHub. Its fields are the outside world, so a test can stand in for it.
type Fetcher struct {
	// Run runs a command without the named environment variables and returns its standard output.
	Run      func(ctx context.Context, unset []string, name string, args ...string) (string, error)
	Get      func(ctx context.Context, url string) ([]byte, error)
	Getenv   func(string) string
	LookPath func(string) (string, error)
}

// System is the Fetcher that uses this computer's gh, ssh and network.
func System() Fetcher {
	return Fetcher{Run: runCommand, Get: httpGet, Getenv: os.Getenv, LookPath: exec.LookPath}
}

// Fetch returns the open pull requests: gh's, else the SSH key's account's public ones.
func (f Fetcher) Fetch(ctx context.Context) (List, error) {
	if _, err := f.LookPath("gh"); err == nil {
		if l, ok := f.gh(ctx); ok {
			return l, nil
		}
	}
	return f.viaSSHKey(ctx)
}

// gh prints a failed call's error body (a 401's JSON) on stdout: only a successful call's output is a list. A stale
// GITHUB_TOKEN or GH_TOKEN (a tmux server keeps the one it started with) outranks the login gh keeps in the keyring:
// when gh fails with one set, it gets a second try without them.
func (f Fetcher) gh(ctx context.Context) (List, bool) {
	out, err := f.runGh(ctx, "api", "graphql", "--paginate", "-f", "query="+ghQuery, "--jq", ghJQ)
	if err != nil {
		return List{}, false
	}
	// Every page starts with the header line: only the first stays.
	header, rest, _ := strings.Cut(out, "\n")
	return Parse(header + "\n" + strings.ReplaceAll("\n"+rest, "\n"+header+"\n", "\n"))
}

// runGh is gh with the second try without the tokens.
func (f Fetcher) runGh(ctx context.Context, args ...string) (string, error) {
	out, err := f.Run(ctx, nil, "gh", args...)
	if err != nil && f.Getenv("GITHUB_TOKEN")+f.Getenv("GH_TOKEN") != "" {
		out, err = f.Run(ctx, []string{"GITHUB_TOKEN", "GH_TOKEN"}, "gh", args...)
	}
	return out, err
}

// State is what became of a pull request: OPEN, CLOSED or MERGED. Empty when gh is missing or cannot say (offline,
// signed out, no access): the caller asks again later.
func (f Fetcher) State(ctx context.Context, url string) string {
	if _, err := f.LookPath("gh"); err != nil {
		return ""
	}
	out, err := f.runGh(ctx, "pr", "view", url, "--json", "state", "--jq", ".state")
	state := strings.TrimSpace(out)
	if err != nil || (state != "OPEN" && state != "CLOSED" && state != "MERGED") {
		return ""
	}
	return state
}

// GitHub greets an SSH key with its account: "Hi LOGIN! You've successfully authenticated, ..."
var sshGreeting = regexp.MustCompile(`(?m)^Hi ([^!]*)!`)

func (f Fetcher) viaSSHKey(ctx context.Context) (List, error) {
	greeting, _ := f.Run(ctx, nil, "ssh", "-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", "git@github.com")
	m := sshGreeting.FindStringSubmatch(greeting)
	if m == nil {
		return List{}, errors.New("no GitHub account found (sign in with: gh auth login)")
	}
	l := List{Login: m[1], Source: "ssh"}
	// GitHub's search gives 100 a page and 1000 in all.
	for page := 1; page <= 10; page++ {
		prs, err := f.searchPage(ctx, m[1], page)
		if err != nil {
			return List{}, err
		}
		l.PRs = append(l.PRs, prs...)
		if len(prs) < 100 {
			break
		}
	}
	return l, nil
}

// searchPage is one page of an account's public open pull requests.
func (f Fetcher) searchPage(ctx context.Context, login string, page int) ([]PR, error) {
	body, err := f.Get(ctx, "https://api.github.com/search/issues?q=is:pr+is:open+author:"+login+"&sort=updated&per_page=100&page="+strconv.Itoa(page))
	if err != nil {
		return nil, err
	}
	var res struct {
		Items []struct {
			RepositoryURL string `json:"repository_url"`
			Number        int    `json:"number"`
			Title         string `json:"title"`
			HTMLURL       string `json:"html_url"`
			Draft         bool   `json:"draft"`
			UpdatedAt     string `json:"updated_at"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, err
	}
	var prs []PR
	for _, it := range res.Items {
		_, repo, _ := strings.Cut(it.RepositoryURL, "/repos/")
		prs = append(prs, PR{Repo: repo, Number: strconv.Itoa(it.Number), Title: it.Title, URL: it.HTMLURL, Draft: it.Draft, Updated: it.UpdatedAt})
	}
	return prs, nil
}

// runCommand returns stdout and stderr together: GitHub's SSH greeting comes on stderr, and gh's output only counts
// when it succeeds.
func runCommand(ctx context.Context, unset []string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = os.Environ()
	for _, k := range unset {
		cmd.Env = append(cmd.Env, k+"=")
	}
	cmd.WaitDelay = time.Second
	if name == "gh" {
		out, err := cmd.Output()
		return string(out), err
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func httpGet(ctx context.Context, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub answered %s", res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 4<<20))
}
