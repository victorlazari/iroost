package prs

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestHTTPGetReturnsTheBodyAndRefusesAnythingButOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	body, err := httpGet(context.Background(), srv.URL+"/x")
	if err != nil || string(body) != `{"ok":true}` {
		t.Fatalf("body = %q, err %v", body, err)
	}
	if _, err := httpGet(context.Background(), srv.URL+"/missing"); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("a 403 must be an error naming the status, got %v", err)
	}
	if _, err := httpGet(context.Background(), "http://127.0.0.1:1/x"); err == nil {
		t.Fatal("nothing listens there: want an error")
	}
	if _, err := httpGet(context.Background(), "://bad"); err == nil {
		t.Fatal("not a URL: want an error")
	}
}

func TestRunCommandEmptiesTheNamedVariablesAndReadsStderrOnlyForSSH(t *testing.T) {
	t.Setenv("PRS_TEST_TOKEN", "secret")
	out, err := runCommand(context.Background(), []string{"PRS_TEST_TOKEN"}, "sh", "-c", `echo "[$PRS_TEST_TOKEN]"; echo warn >&2`)
	if err != nil || out != "[]\nwarn\n" {
		t.Fatalf("out = %q, err %v: the variable is emptied, and ssh's greeting comes on stderr", out, err)
	}
	out, err = runCommand(context.Background(), nil, "sh", "-c", `echo "[$PRS_TEST_TOKEN]"`)
	if err != nil || out != "[secret]\n" {
		t.Fatalf("out = %q, err %v: other variables pass through", out, err)
	}
	if _, err := runCommand(context.Background(), nil, "sh", "-c", "exit 3"); err == nil {
		t.Fatal("a failing command is an error")
	}
}

func TestRunCommandKeepsGhStderrOutOfItsAnswer(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir+"/gh", "#!/bin/sh\necho '{}'\necho 'a warning' >&2\n")
	t.Setenv("PATH", dir+":"+getPath())
	out, err := runCommand(context.Background(), nil, "gh", "api")
	if err != nil || out != "{}\n" {
		t.Fatalf("out = %q, err %v: gh's JSON must not carry its warnings", out, err)
	}
}

func TestSystemIsWiredToThisComputer(t *testing.T) {
	f := System()
	if f.Run == nil || f.Get == nil || f.Getenv == nil || f.LookPath == nil {
		t.Fatalf("System() = %+v", f)
	}
}

func writeScript(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}

func getPath() string { return os.Getenv("PATH") }
