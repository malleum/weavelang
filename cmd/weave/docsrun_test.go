package main

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The docs server runs whatever a page sends it, so the checks that keep it to
// its own pages are worth pinning down: the Host, the Origin, the method and
// the token, each refused on its own. Then one honest request, to show the
// refusals are not all it does.
func TestDocsServerRunsOnlyItsOwnPages(t *testing.T) {
	requireCC(t)
	cacheIn(t)
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no go toolchain to build weave with")
	}
	self := filepath.Join(t.TempDir(), "weave")
	if out, err := exec.Command(goTool, "build", "-o", self, ".").CombinedOutput(); err != nil {
		t.Fatalf("building weave: %v\n%s", err, out)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	const token = "0123456789abcdef"
	srv := httptest.NewUnstartedServer(docsHandler(ln.Addr().String(), token, self))
	srv.Listener.Close()
	srv.Listener = ln
	srv.Start()
	defer srv.Close()

	send := func(method, path, body string, edit func(*http.Request)) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Weave-Token", token)
		if edit != nil {
			edit(req)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}

	code, page := send("GET", "/", "", nil)
	if code != 200 || !strings.Contains(page, `content="`+token+`"`) {
		t.Fatalf("the home page should carry the token; got %d", code)
	}
	if code, _ := send("GET", "/reference.html", "", func(r *http.Request) { r.Host = "evil.example:80" }); code != 403 {
		t.Errorf("a page asked for under another name answered %d, want 403", code)
	}

	program := `{"code":"depths is Source through lines as earth as otherwise 0\nclimbs is depths through pairs through count (lt latter former)\nclimbs\n","input":"1\n2\n1\n3\n4\n","trace":true}`
	refusals := []struct {
		name   string
		method string
		edit   func(*http.Request)
		want   int
	}{
		{"no token", "POST", func(r *http.Request) { r.Header.Del("X-Weave-Token") }, 403},
		{"a wrong token", "POST", func(r *http.Request) { r.Header.Set("X-Weave-Token", "nope") }, 403},
		{"another host", "POST", func(r *http.Request) { r.Host = "rebound.example:" + portOf(ln) }, 403},
		{"another origin", "POST", func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") }, 403},
		{"a GET", "GET", nil, 405},
	}
	for _, c := range refusals {
		if code, body := send(c.method, "/api/run", program, c.edit); code != c.want {
			t.Errorf("%s: got %d (%s), want %d", c.name, code, strings.TrimSpace(body), c.want)
		}
	}
	if code, _ := send("POST", "/api/run", "not json", nil); code != 400 {
		t.Errorf("a body that is not a program answered %d, want 400", code)
	}

	code, body := send("POST", "/api/run", program, func(r *http.Request) {
		r.Header.Set("Origin", "http://"+ln.Addr().String())
	})
	if code != 200 {
		t.Fatalf("an honest run answered %d: %s", code, body)
	}
	var got runResponse
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	if got.Stdout != "3\n" || got.Exit != 0 || len(got.Diagnostics) != 0 {
		t.Fatalf("the climbs program gave %+v", got)
	}
	seen := map[string]string{}
	for _, r := range got.Trace {
		seen[r.Name] = r.Value
	}
	if seen["climbs"] != "3" || !strings.Contains(seen["depths"], "1") {
		t.Errorf("the trace should show each line's value; got %+v", got.Trace)
	}

	// A broken program comes back with where it broke, and is not run.
	code, body = send("POST", "/api/run", `{"code":"x is 1 +\n"}`, nil)
	if code != 200 {
		t.Fatalf("a broken program answered %d", code)
	}
	got = runResponse{}
	json.Unmarshal([]byte(body), &got)
	if len(got.Diagnostics) == 0 || got.Diagnostics[0].Line != 1 {
		t.Errorf("a broken program should report line 1; got %+v", got)
	}
}

func portOf(ln net.Listener) string {
	_, p, _ := net.SplitHostPort(ln.Addr().String())
	return p
}
