// Worker mode: a long-running rendering process speaking a length-prefixed
// JSON protocol over stdin and stdout. It is what the PHP client
// (php/dompdf-go/src/WorkerTransport.php) drives; the protocol is shared between the two.
//
// Protocol (version 1). Every frame is:
//
//	<uint32be length><length bytes of UTF-8 JSON>
//
// Client to worker:
//
//	{"type":"render","id":<int>,"html":"<base64 or raw>",
//	 "options":{...},          // dompdf option names (the set() mapping)
//	 "paper":[size,orientation], "base_path":"...",
//	 "protocol":"...", "base_host":"...",
//	 "encoding":"...",          // loadHtml encoding
//	 "info":[[label,value]],    // addInfo entries before rendering
//	 "canvas":[...],            // page_text/page_line ops after rendering
//	 "encryption":{...},        // setEncryption after rendering
//	 "compress":true,           // output's "compress" (default true)
//	 "resources":"callback"}    // fetch images/urls through the client
//
//	{"type":"resource","id":<int>,"url":"...","status":200,"data":"<base64>"}
//	{"type":"shutdown"}
//
// Worker to client:
//
//	{"type":"ready"}
//	{"type":"result","id":<int>,"pdf":"<base64>","warnings":[...],"ms":<float>}
//	{"type":"error","id":<int>,"message":"..."}
//	{"type":"resource","id":<int>,"url":"..."}   // client must answer
//
// Documents render concurrently on separate goroutines; responses carry the
// request id and may interleave. Resource callbacks are per render request:
// with "resources":"callback", every image and URL the document references is
// requested from the client ("resource" out, "resource" back) instead of being
// read from the worker's filesystem. Fonts and the UA stylesheet are warmed at
// startup so the first document is not slower than the rest.
package main

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// frameWriter serializes frames to stdout.
type frameWriter struct {
	mu  sync.Mutex
	out io.Writer
}

func (w *frameWriter) write(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := binary.Write(w.out, binary.BigEndian, uint32(len(data))); err != nil {
		return err
	}
	_, err = w.out.Write(data)
	return err
}

// frameReader reads length-prefixed frames from stdin.
type frameReader struct {
	in io.Reader
}

func (r *frameReader) read() (map[string]any, error) {
	var n uint32
	if err := binary.Read(r.in, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	if n > 1<<28 {
		return nil, fmt.Errorf("frame too large: %d", n)
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(r.in, data); err != nil {
		return nil, err
	}
	var msg map[string]any
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, err
	}
	return msg, nil
}

func runWorker(args []string) int {
	fs := flag.NewFlagSet("worker", flag.ContinueOnError)
	root := fs.String("root", "", "dompdf installation root")
	fontDir := fs.String("font-dir", "", "font directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	env, err := locateInstall(".")
	if err != nil && *root == "" {
		fmt.Fprintln(os.Stderr, "dompdf:", err)
		return 1
	}
	if *root != "" {
		env = &install{rootDir: *root, basePath: mustGetwd() + string(os.PathSeparator)}
	}

	// Warm the UA stylesheet and font caches with a throw-away document before
	// answering requests.
	warmup(env, *fontDir)

	serveFrames(os.Stdin, os.Stdout, env)
	return 0
}

// serveFrames is runWorker's request loop over explicit streams.
func serveFrames(in io.Reader, out io.Writer, env *install) {
	reader := &frameReader{in: in}
	writer := &frameWriter{out: out}
	writer.write(map[string]any{"type": "ready"})

	resources := newResourceBroker(writer)
	go resources.serve()

	for {
		msg, err := reader.read()
		if err != nil {
			return // stdin closed
		}
		switch msg["type"] {
		case "shutdown":
			writer.write(map[string]any{"type": "bye"})
			return
		case "resource":
			resources.deliver(msg)
		case "render":
			go handleRender(writer, resources, env, msg, "")
		}
	}
}

// warmup renders a tiny document so the worker's first request is not slower
// than the rest (fonts and the UA stylesheet load here).
func warmup(env *install, fontDir string) {
	config := map[string]any{}
	applyInstallDefaults(config, env)
	if fontDir != "" {
		config["fontDir"] = fontDir
		config["fontCache"] = fontDir
	}
	doc, err := renderDocument([]byte("<p>warmup</p>"), config, nil, nil, env)
	if err == nil {
		doc.Output(true)
	}
}

// handleRender renders one document of a render request. A document the engine
// panics on gets an error, as dompdf's exceptions do, and the others go on.
func handleRender(w *frameWriter, rb *resourceBroker, env *install, msg map[string]any, fontDir string) {
	id := msg["id"]
	defer func() {
		if r := recover(); r != nil {
			w.write(map[string]any{"type": "error", "id": id, "message": fmt.Sprint(r)})
		}
	}()
	html := decodePayload(msg["html"])

	req := parseRequest(msg)
	config := req.config
	if fontDir != "" {
		config["fontDir"] = fontDir
		config["fontCache"] = fontDir
	}

	local := *env
	if req.basePath != "" {
		local.basePath = req.basePath
	}

	fetchMode, _ := msg["resources"].(string)
	opts := renderDocOpts{env: &local, fontDir: fontDir, protocol: req.protocol, baseHost: req.baseHost, encoding: req.encoding, info: req.info, encryption: req.encryption}
	if fetchMode == "callback" {
		opts.fetcher = func(url string) ([]byte, bool) {
			resp, err := rb.request(id, url)
			if err != nil {
				return nil, false
			}
			if status, ok := resp["status"].(float64); !ok || status != 200 {
				return nil, false // not served: fall back to local resolution
			}
			switch data := resp["data"].(type) {
			case string:
				if raw, err := base64.StdEncoding.DecodeString(data); err == nil {
					return raw, true
				}
				return []byte(data), true
			}
			return nil, false
		}
	}

	start := time.Now()
	doc, err := renderDocumentOpts(html, config, req.paper, req.canvas, opts)
	if err != nil {
		w.write(map[string]any{"type": "error", "id": id, "message": err.Error()})
		return
	}
	pdfBytes := doc.Output(req.compress)
	warnings := []string{}
	for _, s := range doc.Warnings() {
		warnings = append(warnings, s)
	}
	w.write(map[string]any{
		"type":     "result",
		"id":       id,
		"pdf":      base64.StdEncoding.EncodeToString(pdfBytes),
		"warnings": warnings,
		"ms":       float64(time.Since(start).Microseconds()) / 1000,
	})
}

// decodePayload accepts raw HTML or base64 (payloads beginning with "b64:").
func decodePayload(v any) []byte {
	s, _ := v.(string)
	if len(s) > 4 && s[:4] == "b64:" {
		data, err := base64.StdEncoding.DecodeString(s[4:])
		if err == nil {
			return data
		}
	}
	return []byte(s)
}

// resourceBroker routes resource callbacks between rendering documents and
// the client. Each request gets a channel keyed by its id.
type resourceBroker struct {
	w       *frameWriter
	mu      sync.Mutex
	waiting map[string]chan map[string]any
}

func newResourceBroker(w *frameWriter) *resourceBroker {
	return &resourceBroker{w: w, waiting: map[string]chan map[string]any{}}
}

func (b *resourceBroker) serve() {}

// request asks the client for a URL and blocks until the answer arrives.
func (b *resourceBroker) request(id any, url string) (map[string]any, error) {
	key := fmt.Sprintf("%v|%s", id, url)
	ch := make(chan map[string]any, 1)
	b.mu.Lock()
	b.waiting[key] = ch
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.waiting, key)
		b.mu.Unlock()
	}()
	if err := b.w.write(map[string]any{"type": "resource", "id": id, "url": url}); err != nil {
		return nil, err
	}
	msg, ok := <-ch
	if !ok {
		return nil, fmt.Errorf("resource channel closed")
	}
	return msg, nil
}

// deliver routes a client resource answer to the waiting render.
func (b *resourceBroker) deliver(msg map[string]any) {
	url, _ := msg["url"].(string)
	key := fmt.Sprintf("%v|%s", msg["id"], url)
	b.mu.Lock()
	ch := b.waiting[key]
	b.mu.Unlock()
	if ch != nil {
		ch <- msg
	}
}
