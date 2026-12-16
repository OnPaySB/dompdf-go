// Worker mode tests: concurrent documents must produce the same PDFs as
// one-shot renders, and the protocol must round-trip resources. They drive
// serveFrames over in-process pipes, speaking the length-prefixed frame
// protocol of worker.go.

package main

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/onpaysb/dompdf-go/harness/pdfnorm"
	"github.com/onpaysb/dompdf-go/harness/pdfread"
)

// samePDF compares two PDFs with the harness's normaliser: the /ID, dates and
// compression may differ, everything else must match.
func samePDF(t *testing.T, want, got []byte) pdfnorm.Result {
	t.Helper()
	norm := func(data []byte) []pdfnorm.Line {
		f, err := os.CreateTemp("", "worker-*.pdf")
		if err != nil {
			t.Fatal(err)
		}
		defer os.Remove(f.Name())
		if _, err := f.Write(data); err != nil {
			t.Fatal(err)
		}
		f.Close()
		doc, err := pdfread.Open(f.Name())
		if err != nil {
			t.Fatalf("reading PDF: %v", err)
		}
		lines, err := pdfnorm.Normalize(doc)
		if err != nil {
			t.Fatalf("normalising: %v", err)
		}
		return lines
	}
	return pdfnorm.Compare(norm(want), norm(got), pdfnorm.DefaultTolerances, 5)
}

// repoRoot is the repository root holding fixtures/ and reference/.
func repoRoot(t *testing.T) string {
	t.Helper()
	env, err := locateInstall(".")
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasSuffix(filepath.ToSlash(env.rootDir), "reference/vendor/dompdf/dompdf") {
		root := env.rootDir
		for i := 0; i < 4; i++ {
			root = filepath.Dir(root)
		}
		return root
	}
	t.Fatal("repository layout not found")
	return ""
}

// testEnv locates the installation and fixtures for the tests.
func testEnv(t *testing.T) *install {
	t.Helper()
	root := repoRoot(t)
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	env, err := locateInstall("fixtures/onpay/invoice.html")
	if err != nil {
		t.Fatal(err)
	}
	return env
}

// frameConn speaks the protocol over a pair of pipes. Sends are serialized; a
// single reader goroutine routes messages to per-id channels.
type frameConn struct {
	mu     sync.Mutex
	w      *io.PipeWriter
	muRecv sync.Mutex
	wait   map[string]chan map[string]any
	closed chan struct{}
}

func newFrameConn(w *io.PipeWriter, r *io.PipeReader) *frameConn {
	c := &frameConn{w: w, wait: map[string]chan map[string]any{}, closed: make(chan struct{})}
	go func() {
		defer close(c.closed)
		for {
			var n uint32
			if err := binary.Read(r, binary.BigEndian, &n); err != nil {
				return
			}
			if n > 1<<28 {
				return
			}
			data := make([]byte, n)
			if _, err := io.ReadFull(r, data); err != nil {
				return
			}
			var msg map[string]any
			if err := json.Unmarshal(data, &msg); err != nil {
				return
			}
			key := fmt.Sprintf("%v", msg["id"])
			if msg["id"] == nil {
				key = fmt.Sprintf("%v", msg["type"])
			}
			c.muRecv.Lock()
			ch := c.wait[key]
			c.muRecv.Unlock()
			if ch != nil {
				ch <- msg
			}
		}
	}()
	return c
}

func (c *frameConn) send(t *testing.T, v any) {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := binary.Write(c.w, binary.BigEndian, uint32(len(data))); err != nil {
		t.Fatal(err)
	}
	if _, err := c.w.Write(data); err != nil {
		t.Fatal(err)
	}
}

// register returns the channel messages with this id arrive on.
func (c *frameConn) register(id any) chan map[string]any {
	ch := make(chan map[string]any, 16)
	c.muRecv.Lock()
	c.wait[fmt.Sprintf("%v", id)] = ch
	c.muRecv.Unlock()
	return ch
}

func (c *frameConn) unregister(id any) {
	c.muRecv.Lock()
	delete(c.wait, fmt.Sprintf("%v", id))
	c.muRecv.Unlock()
}

// startWorker starts a worker loop over in-memory pipes.
func startWorker(t *testing.T, env *install) *frameConn {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	go serveFrames(inR, outW, env)
	conn := newFrameConn(inW, outR)
	ch := conn.register("ready")
	ready := <-ch
	conn.unregister("ready")
	if ready["type"] != "ready" {
		t.Fatalf("expected ready, got %v", ready["type"])
	}
	return conn
}

// renderFixture sends a render request and returns the PDF bytes.
func renderFixture(t *testing.T, conn *frameConn, id int, fixture string, extra map[string]any) []byte {
	t.Helper()
	pdf, _ := renderFixtureCount(t, conn, id, fixture, extra)
	return pdf
}

// renderFixtureCount is renderFixture plus the number of resource round-trips.
func renderFixtureCount(t *testing.T, conn *frameConn, id int, fixture string, extra map[string]any) ([]byte, int) {
	t.Helper()
	src, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	absf, err := filepath.Abs(fixture)
	if err != nil {
		t.Fatal(err)
	}
	req := map[string]any{
		"type":      "render",
		"id":        id,
		"html":      string(src),
		"base_path": filepath.Dir(absf) + string(os.PathSeparator),
		"options":   map[string]any{"chroot": []any{filepath.Join(repoRoot(t), "fixtures")}},
	}
	if p, err := os.ReadFile(trimExt(fixture) + ".json"); err == nil {
		var cfg map[string]any
		if err := json.Unmarshal(p, &cfg); err == nil {
			if paper, ok := cfg["paper"]; ok {
				req["paper"] = paper
			}
			delete(cfg, "paper")
			delete(cfg, "canvas")
			if len(cfg) > 0 {
				opts := req["options"].(map[string]any)
				for k, v := range cfg {
					opts[k] = v
				}
			}
		}
	}
	for k, v := range extra {
		req[k] = v
	}
	ch := conn.register(id)
	defer conn.unregister(id)
	conn.send(t, req)
	served := 0
	for {
		var msg map[string]any
		select {
		case msg = <-ch:
		case <-conn.closed:
			t.Fatal("worker closed")
		}
		if msg["type"] == "resource" {
			served++
			// Serve resources from disk relative to the fixture's directory.
			url, _ := msg["url"].(string)
			path := localPathOf(url)
			if !filepath.IsAbs(path) {
				path = filepath.Join(req["base_path"].(string), filepath.FromSlash(path))
			}
			data, err := os.ReadFile(path)
			resp := map[string]any{"type": "resource", "id": msg["id"], "url": msg["url"]}
			if err != nil {
				resp["status"] = 404
			} else {
				resp["status"] = 200
				resp["data"] = base64.StdEncoding.EncodeToString(data)
			}
			conn.send(t, resp)
			continue
		}
		if msg["type"] != "result" {
			t.Fatalf("expected result, got %v", msg)
		}
		pdf, err := base64.StdEncoding.DecodeString(msg["pdf"].(string))
		if err != nil {
			t.Fatal(err)
		}
		return pdf, served
	}
}

func trimExt(p string) string {
	return p[:len(p)-len(filepath.Ext(p))]
}

func localPathOf(url string) string {
	if len(url) > 7 && strings.EqualFold(url[:7], "file://") {
		path := url[7:]
		if len(path) >= 3 && path[0] == '/' && path[2] == ':' {
			path = path[1:]
		}
		return filepath.FromSlash(path)
	}
	return url
}

// TestWorkerConcurrentMatchesOneShot renders the same fixtures concurrently
// over the worker and one-shot through renderDocument, and compares.
func TestWorkerConcurrentMatchesOneShot(t *testing.T) {
	env := testEnv(t)
	fixtures := []string{
		"fixtures/onpay/invoice.html",
		"fixtures/onpay/ticket.html",
		"fixtures/features/frame-counters.html",
	}

	oneShot := map[string][]byte{}
	for _, f := range fixtures {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		req := map[string]any{}
		if p, err := os.ReadFile(trimExt(f) + ".json"); err == nil {
			json.Unmarshal(p, &req)
			delete(req, "canvas")
		}
		paper, _ := req["paper"].([]any)
		delete(req, "paper")
		if _, ok := req["chroot"]; !ok {
			req["chroot"] = []any{filepath.Join(repoRoot(t), "fixtures")}
		}
		local := *env
		absf, err := filepath.Abs(f)
		if err != nil {
			t.Fatal(err)
		}
		local.basePath = filepath.Dir(absf) + string(os.PathSeparator)
		doc, err := renderDocument(src, req, paper, nil, &local)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		oneShot[f] = doc.Output(true)
	}

	conn := startWorker(t, env)
	var wg sync.WaitGroup
	results := make([][]byte, len(fixtures))
	for i, f := range fixtures {
		wg.Add(1)
		go func(i int, f string) {
			defer wg.Done()
			results[i] = renderFixture(t, conn, i+1, f, nil)
		}(i, f)
	}
	wg.Wait()
	conn.send(t, map[string]any{"type": "shutdown"})

	for i, f := range fixtures {
		res := samePDF(t, oneShot[f], results[i])
		if !res.OK() {
			t.Errorf("%s: worker PDF differs from one-shot: %v", f, res.Diffs)
		}
	}
}

// TestWorkerResourceCallbacks renders with resources served by the client and
// compares with the one-shot render that reads the same files locally. The
// fixture references real image files, so the protocol must round-trip them.
func TestWorkerResourceCallbacks(t *testing.T) {
	env := testEnv(t)
	fixture := "fixtures/features/image-formats.html"

	src, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	req := map[string]any{}
	if p, err := os.ReadFile(trimExt(fixture) + ".json"); err == nil {
		json.Unmarshal(p, &req)
		delete(req, "canvas")
	}
	paper, _ := req["paper"].([]any)
	delete(req, "paper")
	if _, ok := req["chroot"]; !ok {
		req["chroot"] = []any{filepath.Join(repoRoot(t), "fixtures")}
	}
	local := *env
	absf, err := filepath.Abs(fixture)
	if err != nil {
		t.Fatal(err)
	}
	local.basePath = filepath.Dir(absf) + string(os.PathSeparator)
	doc, err := renderDocument(src, req, paper, nil, &local)
	if err != nil {
		t.Fatal(err)
	}
	want := doc.Output(true)

	conn := startWorker(t, env)
	got, served := renderFixtureCount(t, conn, 1, fixture, map[string]any{"resources": "callback"})
	conn.send(t, map[string]any{"type": "shutdown"})

	if served == 0 {
		t.Error("no resources round-tripped through the protocol")
	}
	res := samePDF(t, want, got)
	if !res.OK() {
		t.Errorf("callback PDF differs from one-shot: %v", res.Diffs)
	}
}
