package main

// `weave docs` serves the documentation site, and runs the examples on it.
//
// Running code a web page sends is the whole point of the site and also the
// one thing in this compiler that a stranger could try to reach, so the
// endpoint is shut to everything but the pages it served:
//
//   - It listens on 127.0.0.1 only.
//   - A request must name this server as its Host — so a page on another
//     site that has pointed some hostname at 127.0.0.1 (DNS rebinding) is
//     refused — and, when it says where it came from, must have come from
//     here.
//   - It must carry the token printed into every page this server rendered.
//     A page from anywhere else cannot read that token, and sending the custom
//     header at all needs a CORS preflight this server never grants.
//
// A program it runs is one the reader wrote or changed on this machine, and it
// runs under the same limits the editor's tracer uses: a time limit, a memory
// ceiling, a cap on how much output comes back, and two at a time.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/malleum/weave/internal/check"
	"github.com/malleum/weave/internal/codegen"
	"github.com/malleum/weave/internal/diag"
	"github.com/malleum/weave/internal/docs"
	"github.com/malleum/weave/internal/parser"
	"github.com/malleum/weave/internal/style"
)

const (
	runTimeLimit   = 10 * time.Second // compile and run, together
	traceTimeLimit = 3 * time.Second  // per definition, as the tracer counts it
	runMemoryCap   = 1 << 30
	runOutputCap   = 256 << 10
	runCodeCap     = 256 << 10
)

// serveDocs serves the site on ln until the process is stopped.
func serveDocs(ln net.Listener) error {
	tokenBytes := make([]byte, 16)
	if _, err := rand.Read(tokenBytes); err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	h := docsHandler(ln.Addr().String(), hex.EncodeToString(tokenBytes), self)

	st := style.For(os.Stdout)
	fmt.Printf("%s http://%s\n", st.Accent("the docs are at"), ln.Addr())
	fmt.Printf("%s\n", st.Dim("every example on them runs here; press ctrl-c to stop"))
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	return srv.Serve(ln)
}

// docsHandler answers for the site at addr. Pages carry token, and the run
// endpoint wants it back; programs run through the weave binary at self.
func docsHandler(addr, token, self string) http.Handler {
	site := docs.NewSite()
	_, port, _ := net.SplitHostPort(addr)
	hosts := map[string]bool{"127.0.0.1:" + port: true, "localhost:" + port: true}
	r := &runner{self: self, slots: make(chan struct{}, 2), cache: map[string][]byte{}}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/run", func(w http.ResponseWriter, req *http.Request) {
		if !hosts[req.Host] {
			http.Error(w, "this server answers only to 127.0.0.1 and localhost", http.StatusForbidden)
			return
		}
		if o := req.Header.Get("Origin"); o != "" && !hosts[strings.TrimPrefix(o, "http://")] {
			http.Error(w, "cross-origin requests are not served", http.StatusForbidden)
			return
		}
		if req.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		if req.Header.Get("X-Weave-Token") != token {
			http.Error(w, "this page was not served by this `weave docs`; reload it", http.StatusForbidden)
			return
		}
		r.serve(w, req)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, req *http.Request) {
		if !hosts[req.Host] {
			http.Error(w, "this server answers only to 127.0.0.1 and localhost", http.StatusForbidden)
			return
		}
		path := strings.TrimPrefix(req.URL.Path, "/")
		body, kind, ok := site.Page(path, token)
		if !ok {
			http.NotFound(w, req)
			return
		}
		w.Header().Set("Content-Type", kind)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Write(body)
	})
	return mux
}

type runner struct {
	self  string
	slots chan struct{}

	mu    sync.Mutex
	cache map[string][]byte
	order []string
}

type runRequest struct {
	Code  string `json:"code"`
	Input string `json:"input"`
	Trace bool   `json:"trace"`
}

type runDiagnostic struct {
	Line     int    `json:"line"`
	Col      int    `json:"col"`
	Msg      string `json:"msg"`
	Hint     string `json:"hint,omitempty"`
	Severity string `json:"severity"`
}

type traceRecord struct {
	Line  int    `json:"line"`
	Name  string `json:"name"`
	Value string `json:"value"`
	Fn    bool   `json:"fn,omitempty"`
	Cut   bool   `json:"cut,omitempty"`
}

type runResponse struct {
	Stdout      string          `json:"stdout"`
	Stderr      string          `json:"stderr"`
	Exit        int             `json:"exit"`
	TimedOut    bool            `json:"timedOut,omitempty"`
	Limit       string          `json:"limit,omitempty"`
	Ms          int64           `json:"ms"`
	Diagnostics []runDiagnostic `json:"diagnostics"`
	Trace       []traceRecord   `json:"trace"`
}

func (r *runner) serve(w http.ResponseWriter, req *http.Request) {
	var in runRequest
	body, err := io.ReadAll(io.LimitReader(req.Body, 2*runCodeCap+1))
	if err != nil || len(body) > 2*runCodeCap || json.Unmarshal(body, &in) != nil {
		http.Error(w, "the request is not a program", http.StatusBadRequest)
		return
	}
	if len(in.Code) > runCodeCap || len(in.Input) > runCodeCap {
		http.Error(w, "the program or its input is too large", http.StatusRequestEntityTooLarge)
		return
	}

	key := strconv.FormatBool(in.Trace) + "\x00" + in.Code + "\x00" + in.Input
	r.mu.Lock()
	cached, ok := r.cache[key]
	r.mu.Unlock()
	if !ok {
		r.slots <- struct{}{}
		resp := r.run(in)
		<-r.slots
		cached, _ = json.Marshal(resp)
		r.remember(key, cached)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(cached)
}

// remember keeps the last few hundred answers: the same example on the same
// input answers the same thing, and a reader moving between pages asks again.
func (r *runner) remember(key string, val []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.cache[key]; !ok {
		r.order = append(r.order, key)
	}
	r.cache[key] = val
	for len(r.order) > 400 {
		delete(r.cache, r.order[0])
		r.order = r.order[1:]
	}
}

func (r *runner) run(in runRequest) runResponse {
	start := time.Now()
	resp := runResponse{Diagnostics: []runDiagnostic{}, Trace: []traceRecord{}}

	dir, err := os.MkdirTemp("", "weave-docs-")
	if err != nil {
		resp.Stderr = err.Error()
		resp.Exit = 1
		return resp
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "example.weave")
	if err := os.WriteFile(path, []byte(in.Code), 0o644); err != nil {
		resp.Stderr = err.Error()
		resp.Exit = 1
		return resp
	}

	// What is wrong with it, structured, so the page can mark the line.
	bag := diag.New("example.weave", in.Code)
	file := parser.Parse(in.Code, bag)
	fnLines := map[int]bool{}
	if bag.Empty() {
		info := check.File(file, bag)
		if bag.Empty() {
			codegen.Generate(file, info, bag, codegen.Options{})
		}
	}
	for _, d := range file.Decls {
		if d.Arity() > 0 {
			fnLines[d.NamePos.Line] = true
		}
	}
	// A type declaration's line traces its constructors and field readers,
	// which say nothing the line itself does not.
	typeLines := map[int]bool{}
	for _, td := range file.Types {
		typeLines[td.NamePos.Line] = true
	}
	errs := false
	for _, d := range bag.All() {
		sev := "error"
		if d.Soft || d.Warning {
			sev = "warning"
		} else {
			errs = true
		}
		resp.Diagnostics = append(resp.Diagnostics, runDiagnostic{
			Line: d.Pos.Line, Col: d.Pos.Col, Msg: d.Msg, Hint: d.Hint, Severity: sev,
		})
	}

	var wg sync.WaitGroup
	if in.Trace {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, _, _, _ := r.exec(dir, in.Input, runTimeLimit+traceTimeLimit, "trace",
				"-timeout", traceTimeLimit.String(), "-memory", strconv.Itoa(runMemoryCap>>20), path)
			resp.Trace = parseTrace(out, fnLines, typeLines)
		}()
	}
	if errs {
		resp.Stderr = bag.String()
		resp.Exit = 1
	} else {
		out, errOut, code, timedOut := r.exec(dir, in.Input, runTimeLimit, "run", "-opt", "-O1", path)
		resp.Stdout, resp.Stderr, resp.Exit, resp.TimedOut = out, errOut, code, timedOut
		if timedOut {
			resp.Limit = runTimeLimit.String()
		}
	}
	wg.Wait()
	resp.Stderr = strings.ReplaceAll(resp.Stderr, path, "example.weave")
	resp.Ms = time.Since(start).Milliseconds()
	return resp
}

// exec runs this compiler on a program in dir, under the limits.
func (r *runner) exec(dir, input string, limit time.Duration, args ...string) (stdout, stderr string, code int, timedOut bool) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.self, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(input)
	var out, errOut capped
	out.max, errOut.max = runOutputCap, runOutputCap
	cmd.Stdout, cmd.Stderr = &out, &errOut
	cmd.Env = append(os.Environ(), fmt.Sprintf("WEAVE_MEM_CAP=%d", runMemoryCap), "NO_COLOR=1")
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	if ctx.Err() != nil {
		return out.String(), errOut.String(), -1, true
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		return out.String(), err.Error(), 1, false
	}
	s := out.String()
	if out.cut {
		s += "\n… (output cut short at 256 KB)"
	}
	return s, errOut.String(), code, false
}

// parseTrace reads `weave trace` records: LINE<TAB>NAME<TAB>VALUE.
func parseTrace(out string, fnLines, skip map[int]bool) []traceRecord {
	recs := []traceRecord{}
	for _, l := range strings.Split(out, "\n") {
		parts := strings.SplitN(l, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		line, err := strconv.Atoi(parts[0])
		if err != nil || line <= 0 || skip[line] {
			continue
		}
		v := parts[2]
		recs = append(recs, traceRecord{
			Line: line, Name: parts[1], Value: v,
			Fn:  fnLines[line] && parts[1] != "",
			Cut: v == traceTimedOut || v == traceOverMemory || v == traceCrashed,
		})
	}
	return recs
}

// capped is a buffer that stops growing at max.
type capped struct {
	bytes.Buffer
	max int
	cut bool
}

func (c *capped) Write(p []byte) (int, error) {
	if room := c.max - c.Len(); room < len(p) {
		if room > 0 {
			c.Buffer.Write(p[:room])
		}
		c.cut = true
		return len(p), nil
	}
	return c.Buffer.Write(p)
}
