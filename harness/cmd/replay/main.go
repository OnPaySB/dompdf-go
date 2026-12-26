// Command replay checks the Go PDF writer against Cpdf. It runs the Cpdf calls recorded by reference/trace.php
// on pdf.Cpdf and compares the uncompressed output byte for byte with what PHP wrote, and every recorded query
// result (text widths, font heights) with what Go returns.
//
//	go run ./harness/cmd/replay -record -filter onpay/   record traces with PHP, then replay them
//	go run ./harness/cmd/replay                          replay the traces in harness/out/trace
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/pprof"
	"sort"
	"strings"
	"time"

	"github.com/onpaysb/dompdf-go/harness/fixtures"
	"github.com/onpaysb/dompdf-go/harness/pdfread"
	"github.com/onpaysb/dompdf-go/pdf"
)

type trace struct {
	Args           []json.RawMessage   `json:"args"`
	FileIdentifier string              `json:"fileIdentifier"`
	Calls          [][]json.RawMessage `json:"calls"`
	CanvasInfo     map[string]string   `json:"canvasInfo"`
	CanvasOptions  []json.RawMessage   `json:"canvasOptions"`
	Canvas         [][]json.RawMessage `json:"canvas"`
}

func main() {
	// replay checks Cpdf's objects byte for byte, so it runs without the image
	// shortcuts (opaque PNGs and direct backgrounds, verified in parity instead)
	pdf.ImageShortcuts = false
	filter := flag.String("filter", "", "only fixtures whose path contains this")
	record := flag.Bool("record", false, "record the traces with PHP first")
	verbose := flag.Bool("v", false, "show every query mismatch")
	compressed := flag.Bool("z", false, "write compressed streams and compare them decoded")
	runs := flag.Int("runs", 1, "replay each trace this many times and report the median time")
	canvas := flag.Bool("canvas", false, "replay the adapter calls through pdf.Canvas instead of the Cpdf calls")
	cpuprofile := flag.String("cpuprofile", "", "write a CPU profile of the replays to this file")
	flag.Parse()
	if *cpuprofile != "" {
		f, err := os.Create(*cpuprofile)
		if err != nil {
			fail(err)
		}
		pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}

	root := fixtures.Root()
	traceDir := filepath.Join(root, "harness", "out", "trace")

	if *record {
		list, err := fixtures.Find(root, *filter)
		if err != nil {
			fail(err)
		}
		for _, f := range list {
			name := strings.TrimSuffix(strings.TrimPrefix(f, "fixtures/"), filepath.Ext(f))
			out := filepath.Join(traceDir, filepath.FromSlash(name))
			os.RemoveAll(out)
			args := append(append([]string{}, fixtures.PHPArgs...), filepath.Join(root, "reference", "trace.php"), filepath.Join(root, f), out)
			cmd := exec.Command("php", args...)
			cmd.Stderr = os.Stderr
			if b, err := cmd.Output(); err != nil {
				fmt.Printf("%-50s record failed: %v %s\n", name, err, b)
			}
		}
	}

	var dirs []string
	filepath.WalkDir(traceDir, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Name() == "trace.json" {
			rel, _ := filepath.Rel(traceDir, filepath.Dir(p))
			if strings.Contains(filepath.ToSlash(rel), *filter) {
				dirs = append(dirs, filepath.Dir(p))
			}
		}
		return nil
	})
	sort.Strings(dirs)

	var ok, failed, skipped int
	for _, dir := range dirs {
		rel, _ := filepath.Rel(traceDir, dir)
		name := filepath.ToSlash(rel)
		res := replay(dir, *verbose, *compressed, *canvas)
		if *runs > 1 && res.err == "" && res.skip == "" {
			ms := []float64{res.ms}
			for range *runs - 1 {
				ms = append(ms, replay(dir, false, *compressed, *canvas).ms)
			}
			sort.Float64s(ms)
			res.ms = ms[len(ms)/2]
		}
		switch {
		case res.skip != "":
			skipped++
			fmt.Printf("%-50s SKIP %s\n", name, res.skip)
		case res.err != "":
			failed++
			fmt.Printf("%-50s FAIL %s\n", name, res.err)
		default:
			ok++
			how := "OK  "
			if res.decoded {
				how = "OK~ "
			}
			fmt.Printf("%-50s %s %d calls, %d bytes, %.1f ms\n", name, how, res.calls, res.bytes, res.ms)
		}
	}
	fmt.Printf("\n%d OK, %d failed, %d skipped\n", ok, failed, skipped)
	if failed > 0 {
		pprof.StopCPUProfile()
		os.Exit(1)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}

type result struct {
	calls   int
	bytes   int
	ms      float64
	err     string
	skip    string
	decoded bool // equal only once streams are decoded
}

// compareObjects compares two PDFs object by object: dictionaries without /Length, and streams decoded.
func compareObjects(want, got []byte) string {
	a, err := pdfread.Parse(want)
	if err != nil {
		return "PHP output: " + err.Error()
	}
	b, err := pdfread.Parse(got)
	if err != nil {
		return "Go output: " + err.Error()
	}
	if len(a.Objects) != len(b.Objects) {
		return fmt.Sprintf("%d objects, Go %d", len(a.Objects), len(b.Objects))
	}
	ids := make([]int, 0, len(a.Objects))
	for id := range a.Objects {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		oa, ob := a.Objects[id], b.Objects[id]
		sa, isStreamA := oa.(*pdfread.Stream)
		sb, isStreamB := ob.(*pdfread.Stream)
		if isStreamA != isStreamB {
			return fmt.Sprintf("object %d: stream in one only", id)
		}
		if !isStreamA {
			if fa, fb := pdfread.Format(oa), pdfread.Format(ob); fa != fb {
				return fmt.Sprintf("object %d:\n    PHP: %.200s\n    Go:  %.200s", id, fa, fb)
			}
			continue
		}
		// Length depends on the compressor, and Filter only says whether the stream was compressed
		da, db := pdfread.Dict{}, pdfread.Dict{}
		for k, v := range sa.Dict {
			if k != "Length" && !(k == "Filter" && v == pdfread.Name("FlateDecode")) {
				da[k] = v
			}
		}
		for k, v := range sb.Dict {
			if k != "Length" && !(k == "Filter" && v == pdfread.Name("FlateDecode")) {
				db[k] = v
			}
		}
		if fa, fb := pdfread.Format(da), pdfread.Format(db); fa != fb {
			return fmt.Sprintf("object %d dictionary:\n    PHP: %.200s\n    Go:  %.200s", id, fa, fb)
		}
		ca, errA := a.Decode(sa)
		cb, errB := b.Decode(sb)
		if errA != nil || errB != nil {
			return fmt.Sprintf("object %d: decode: %v / %v", id, errA, errB)
		}
		if !bytes.Equal(ca, cb) {
			return fmt.Sprintf("object %d stream (%s): %s", id, pdfread.Format(da), firstDiff(ca, cb))
		}
	}
	return ""
}

func replay(dir string, verbose, compressed, canvas bool) (res result) {
	data, err := os.ReadFile(filepath.Join(dir, "trace.json"))
	if err != nil {
		return result{err: err.Error()}
	}
	var t trace
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&t); err != nil {
		return result{err: err.Error()}
	}
	for _, call := range t.Calls {
		var m string
		json.Unmarshal(call[0], &m)
		switch m {
		case "setEncryption":
			return result{skip: m + " not supported yet"}
		case "addSvgFromFile":
			return result{skip: "SVG images aren't drawn the way dompdf does"}
		}
	}

	var box []float64
	json.Unmarshal(t.Args[0], &box)
	var unicode bool
	json.Unmarshal(t.Args[1], &unicode)
	var fontcache, tmp string
	json.Unmarshal(t.Args[2], &fontcache)
	json.Unmarshal(t.Args[3], &tmp)

	defer func() {
		if r := recover(); r != nil {
			res = result{err: fmt.Sprint("panic: ", r)}
		}
	}()

	calls := t.Calls
	if canvas {
		calls = t.Canvas
		for _, call := range calls {
			if string(call[0]) == `"page_script"` {
				return result{skip: "page_script callbacks can't be replayed"}
			}
		}
	}

	// Decode the arguments first, so the timing covers only the PDF writer
	type decoded struct {
		m    string
		args []any
	}
	dec2 := make([]decoded, len(calls))
	for i, call := range calls {
		json.Unmarshal(call[0], &dec2[i].m)
		d := json.NewDecoder(bytes.NewReader(call[1]))
		d.UseNumber()
		d.Decode(&dec2[i].args)
	}

	start := time.Now()
	var c *pdf.Cpdf
	var cv *pdf.Canvas
	if canvas {
		var ratio float64
		var subset bool
		json.Unmarshal(t.CanvasOptions[0], &ratio)
		json.Unmarshal(t.CanvasOptions[1], &subset)
		cv = pdf.NewCanvas([4]float64{box[0], box[1], box[2], box[3]}, pdf.CanvasOptions{FontCache: fontcache, TempDir: tmp, FontSubsetting: subset, FontHeightRatio: ratio})
		for _, k := range []string{"Producer", "CreationDate", "ModDate"} {
			cv.AddInfo(k, t.CanvasInfo[k])
		}
		c = cv.PDF()
	} else {
		c = pdf.New([4]float64{box[0], box[1], box[2], box[3]}, unicode, fontcache, tmp)
	}
	mismatches := 0
	var firstMismatch string
	for i, call := range calls {
		m, args := dec2[i].m, dec2[i].args
		a := argList{args: args, dir: dir}
		var got float64
		var isQuery bool
		switch {
		case !canvas:
			got, isQuery = run(c, m, a)
		case m == "cpdf":
			var inner string
			sub := args
			inner = sub[0].(string)
			subArgs, _ := sub[1].([]any)
			m = "cpdf." + inner
			got, isQuery = run(c, inner, argList{args: subArgs, dir: dir})
			if len(sub) > 2 {
				call = append(call[:2:2], mustJSON(sub[2]))
			}
		default:
			got, isQuery = runCanvas(cv, m, a)
		}
		if len(call) > 2 && isQuery {
			var want float64
			if string(call[2]) == "true" {
				want = 1
			} else {
				json.Unmarshal(call[2], &want)
			}
			if got != want {
				mismatches++
				msg := fmt.Sprintf("call %d %s(%s) = %v, PHP %v", i, m, strings.TrimSpace(string(call[1])), got, want)
				if firstMismatch == "" {
					firstMismatch = msg
				}
				if verbose {
					fmt.Println("  " + msg)
				}
			}
		}
	}
	c.FileIdentifier = t.FileIdentifier
	out := c.Output(!compressed)
	ms := float64(time.Since(start).Microseconds()) / 1000

	want, err := os.ReadFile(filepath.Join(dir, "expected.pdf"))
	if err != nil {
		return result{err: err.Error()}
	}
	os.WriteFile(filepath.Join(dir, "actual.pdf"), out, 0o666)
	if mismatches > 0 {
		return result{err: fmt.Sprintf("%d query mismatches, first: %s", mismatches, firstMismatch)}
	}
	if compressed || !bytes.Equal(out, want) {
		// Image streams are compressed by GD/libpng in PHP: compare object by object, streams decoded
		if msg := compareObjects(want, out); msg != "" {
			return result{err: msg + "\n    first byte difference: " + firstDiff(want, out)}
		}
		return result{calls: len(calls), bytes: len(out), ms: ms, decoded: true}
	}
	return result{calls: len(calls), bytes: len(out), ms: ms}
}

func firstDiff(want, got []byte) string {
	n := min(len(want), len(got))
	i := 0
	for i < n && want[i] == got[i] {
		i++
	}
	from := max(0, i-60)
	return fmt.Sprintf("differs at byte %d of %d (Go %d)\n    PHP: %q\n    Go:  %q", i, len(want), len(got),
		want[from:min(len(want), i+60)], got[from:min(len(got), i+60)])
}

type argList struct {
	args []any
	dir  string
}

func (a argList) num(i int) float64 {
	if i >= len(a.args) {
		return 0
	}
	switch v := a.args[i].(type) {
	case json.Number:
		f, _ := v.Float64()
		return f
	case bool:
		if v {
			return 1
		}
	case string:
		var f float64
		fmt.Sscan(v, &f)
		return f
	}
	return 0
}

func (a argList) str(i int) string {
	if i >= len(a.args) {
		return ""
	}
	switch v := a.args[i].(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	}
	return ""
}

func (a argList) boolean(i int, def bool) bool {
	if i >= len(a.args) {
		return def
	}
	switch v := a.args[i].(type) {
	case bool:
		return v
	case json.Number:
		f, _ := v.Float64()
		return f != 0
	case string:
		return v != "" && v != "0"
	}
	return false
}

func (a argList) nums(i int) []float64 {
	var out []float64
	if i >= len(a.args) {
		return nil
	}
	switch v := a.args[i].(type) {
	case []any:
		out = []float64{}
		for j := range v {
			if v[j] == nil {
				break
			}
			out = append(out, argList{args: v}.num(j))
		}
	case map[string]any:
		out = []float64{}
		for j := 0; ; j++ {
			x, ok := v[fmt.Sprint(j)]
			if !ok || x == nil {
				break
			}
			out = append(out, argList{args: []any{x}}.num(0))
		}
	}
	return out
}

func (a argList) color(i int) pdf.Color {
	if s, ok := a.args[i].(string); ok {
		return pdf.StringColor(s)
	}
	v := a.nums(i)
	var c pdf.Color
	c.N = min(len(v), 4)
	copy(c.V[:], v)
	return c
}

func (a argList) path(i int) string {
	p := a.str(i)
	if strings.HasPrefix(p, "@") {
		return filepath.Join(a.dir, p[1:])
	}
	return p
}

// run calls a Cpdf method. It returns the result of queries and of calls returning an ID.
func run(c *pdf.Cpdf, m string, a argList) (float64, bool) {
	switch m {
	case "selectFont":
		return float64(c.SelectFont(a.str(0), a.boolean(2, true), a.boolean(3, true))), true
	case "addInfo":
		c.AddInfo(a.str(0), a.str(1))
	case "saveState":
		c.SaveState(int(a.num(0)))
	case "restoreState":
		c.RestoreState(int(a.num(0)))
	case "setColor":
		c.SetColor(a.color(0), a.boolean(1, false))
	case "setStrokeColor":
		c.SetStrokeColor(a.color(0), a.boolean(1, false))
	case "setLineStyle":
		width := 1.0
		if len(a.args) > 0 {
			width = a.num(0)
		}
		c.SetLineStyle(width, a.str(1), a.str(2), a.nums(3), a.num(4))
	case "setLineTransparency":
		c.SetLineTransparency(a.str(0), a.num(1))
	case "setFillTransparency":
		c.SetFillTransparency(a.str(0), a.num(1))
	case "line":
		c.Line(a.num(0), a.num(1), a.num(2), a.num(3), a.boolean(4, true))
	case "curve":
		c.Curve(a.num(0), a.num(1), a.num(2), a.num(3), a.num(4), a.num(5), a.num(6), a.num(7))
	case "ellipse":
		nSeg := 8
		if len(a.args) > 5 {
			nSeg = int(a.num(5))
		}
		afinish := 360.0
		if len(a.args) > 7 {
			afinish = a.num(7)
		}
		c.Ellipse(a.num(0), a.num(1), a.num(2), a.num(3), a.num(4), nSeg, a.num(6), afinish,
			a.boolean(8, true), a.boolean(9, false), a.boolean(10, true), a.boolean(11, false))
	case "polygon":
		c.Polygon(a.nums(0), a.boolean(1, false))
	case "filledRectangle":
		c.FilledRectangle(a.num(0), a.num(1), a.num(2), a.num(3))
	case "rectangle":
		c.Rectangle(a.num(0), a.num(1), a.num(2), a.num(3))
	case "rect":
		c.Rect(a.num(0), a.num(1), a.num(2), a.num(3))
	case "stroke":
		c.Stroke(a.boolean(0, false))
	case "fill":
		c.Fill()
	case "fillStroke":
		c.FillStroke(a.boolean(0, false))
	case "save":
		c.Save()
	case "restore":
		c.Restore()
	case "clippingRectangle":
		c.ClippingRectangle(a.num(0), a.num(1), a.num(2), a.num(3))
	case "clippingRectangleRounded":
		c.ClippingRectangleRounded(a.num(0), a.num(1), a.num(2), a.num(3), a.num(4), a.num(5), a.num(6), a.num(7))
	case "clippingPolygon":
		c.ClippingPolygon(a.nums(0))
	case "clip":
		c.Clip()
	case "clippingEnd":
		c.ClippingEnd()
	case "scale":
		c.Scale(a.num(0), a.num(1), a.num(2), a.num(3))
	case "translate":
		c.Translate(a.num(0), a.num(1))
	case "rotate":
		c.Rotate(a.num(0), a.num(1), a.num(2))
	case "skew":
		c.Skew(a.num(0), a.num(1), a.num(2), a.num(3))
	case "transform":
		tm := a.nums(0)
		c.Transform([6]float64{tm[0], tm[1], tm[2], tm[3], tm[4], tm[5]})
	case "newPage":
		return float64(c.NewPage()), true
	case "addText":
		c.AddText(a.num(0), a.num(1), a.num(2), a.str(3), a.num(4), a.num(5), a.num(6))
	case "addPngFromFile":
		c.AddPngFromFile(a.path(0), a.num(1), a.num(2), a.num(3), a.num(4))
	case "addImagePng":
		var data []byte
		if p := a.path(0); p != "" {
			data, _ = os.ReadFile(p)
		}
		c.AddImagePng(data, a.str(1), a.num(2), a.num(3), a.num(4), a.num(5), a.boolean(6, false), a.boolean(7, false))
	case "addJpegFromFile":
		c.AddJpegFromFile(a.path(0), a.num(1), a.num(2), a.num(3), a.num(4))
	case "addLink":
		c.AddLink(a.str(0), a.num(1), a.num(2), a.num(3), a.num(4))
	case "addInternalLink":
		c.AddInternalLink(a.str(0), a.num(1), a.num(2), a.num(3), a.num(4))
	case "addDestination":
		c.AddDestination(a.str(0), a.str(1), a.num(2), a.num(3), a.num(4))
	case "openHere":
		c.OpenHere(a.str(0), a.num(1), a.num(2), a.num(3))
	case "addJavascript":
		c.AddJavascript(a.str(0))
	case "openObject":
		return float64(c.OpenObject()), true
	case "reopenObject":
		c.ReopenObject(int(a.num(0)))
	case "closeObject":
		c.CloseObject()
	case "stopObject":
		c.StopObject(int(a.num(0)))
	case "addObject":
		opt := "add"
		if len(a.args) > 1 {
			opt = a.str(1)
		}
		c.AddObject(int(a.num(0)), opt)
	case "getTextWidth":
		return c.TextWidth(a.num(0), a.str(1), a.num(2), a.num(3)), true
	case "getFontHeight":
		return c.FontHeight(a.num(0)), true
	case "getFontXHeight":
		return c.FontXHeight(a.num(0)), true
	case "getFontDescender":
		return c.FontDescender(a.num(0)), true
	default:
		panic("unknown call " + m)
	}
	return 0, false
}
