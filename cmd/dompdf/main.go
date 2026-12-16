// Command dompdf renders HTML to PDF, and runs as a worker for PHP.
//
// Render modes:
//
//	dompdf <in.html> <out.pdf> [--runs=N] [--options=file.json]
//	    The harness contract (the reference/render.php shape): options come
//	    from <in>.json beside the HTML or --options, the chroot is the nearest
//	    "fixtures" directory above the input (else the input's directory), and
//	    the last stdout line is the timing JSON render.php prints.
//
//	dompdf render [flags] [input.html|-] [output.pdf|-]
//	    The CLI: an HTML file or stdin to a PDF file or stdout. Every dompdf
//	    option is a flag named after its set() key (--dpi=96,
//	    --default-font=serif, ...); --paper, --orientation, --base-path,
//	    --chroot, --root, --font-dir and --runs are the non-option flags.
//
//	dompdf worker [flags]
//	    The worker: a long-running process speaking the length-prefixed JSON
//	    protocol of worker.go over stdin and stdout.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/onpaysb/dompdf-go/dompdf"
	"github.com/onpaysb/dompdf-go/internal/version"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "worker":
			os.Exit(runWorker(os.Args[2:]))
		case "render":
			os.Exit(runCLI(os.Args[2:]))
		case "help", "-h", "--help":
			usage()
			return
		case "version", "--version":
			fmt.Println("dompdf-go " + version.String())
			return
		}
	}
	os.Exit(runContract(os.Args[1:]))
}

func usage() {
	fmt.Fprint(os.Stderr, `Usage:
  dompdf <in.html> <out.pdf> [--runs=N] [--options=file.json]   render with fixture options, timing JSON
  dompdf render [flags] [input.html|-] [output.pdf|-]           render with option flags
  dompdf worker [flags]                                        run as a rendering worker
  dompdf --version                                             print the version
`)
}

// runContract is the <in> <out> [--runs=N] contract of the parity and
// benchmark harness: the same behavior as reference/render.php.
func runContract(args []string) int {
	rest := []string{}
	runs := 1
	optionsFile := ""
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, "--runs="):
			runs, _ = strconv.Atoi(strings.TrimPrefix(a, "--runs="))
		case strings.HasPrefix(a, "--options="):
			optionsFile = strings.TrimPrefix(a, "--options=")
		default:
			rest = append(rest, a)
		}
	}
	if runs < 1 {
		runs = 1
	}
	if len(rest) < 2 {
		usage()
		return 2
	}
	input, output := rest[0], rest[1]

	// Options come from the JSON file beside the HTML (render.php).
	if optionsFile == "" {
		base := strings.TrimSuffix(strings.TrimSuffix(input, ".html"), ".htm")
		if _, err := os.Stat(base + ".json"); err == nil {
			optionsFile = base + ".json"
		}
	}
	config := map[string]any{}
	if optionsFile != "" {
		data, err := os.ReadFile(optionsFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "dompdf:", err)
			return 1
		}
		if err := json.Unmarshal(data, &config); err != nil {
			fmt.Fprintln(os.Stderr, "dompdf:", err)
			return 1
		}
	}
	paper, _ := config["paper"].([]any)
	canvasOps, _ := config["canvas"].([]any)
	delete(config, "paper")
	delete(config, "canvas")

	env, err := locateInstall(input)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dompdf:", err)
		return 1
	}
	applyInstallDefaults(config, env)

	html, err := os.ReadFile(input)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dompdf:", err)
		return 1
	}

	times := make([]float64, 0, runs)
	var pdfBytes []byte
	var warnings []string
	for i := 0; i < runs; i++ {
		start := time.Now()
		doc, err := renderDocument(html, config, paper, canvasOps, env)
		if err != nil {
			fmt.Fprintln(os.Stderr, "dompdf:", err)
			return 1
		}
		pdfBytes = doc.Output(true)
		warnings = doc.Warnings()
		times = append(times, float64(time.Since(start).Microseconds())/1000)
	}

	if err := os.WriteFile(output, pdfBytes, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "dompdf:", err)
		return 1
	}

	warm := times
	if len(times) > 1 {
		warm = times[1:]
	}
	sorted := append([]float64{}, warm...)
	sort.Float64s(sorted)
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	unique := []string{}
	seen := map[string]bool{}
	for _, w := range warnings {
		if !seen[w] {
			seen[w] = true
			unique = append(unique, w)
		}
	}
	out := map[string]any{
		"first_ms":  round3(times[0]),
		"median_ms": round3(sorted[len(sorted)/2]),
		"min_ms":    round3(sorted[0]),
		"runs":      runs,
		"bytes":     len(pdfBytes),
		"peak_mb":   float64(mem.Sys) / 1048576,
		"warnings":  unique,
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	enc.Encode(out)
	return 0
}

func round3(v float64) float64 {
	r, _ := strconv.ParseFloat(fmt.Sprintf("%.3f", v), 64)
	return r
}

// renderDocument runs one document through the engine like render.php does.
func renderDocument(html []byte, config map[string]any, paper, canvasOps []any, env *install) (*dompdf.Dompdf, error) {
	return renderDocumentOpts(html, config, paper, canvasOps, renderDocOpts{env: env})
}

// renderDocOpts are the per-request extras of renderDocument: the worker adds
// a resource fetcher and a font directory override, and the client's request
// the loadHtml encoding, addInfo entries and encryption.
type renderDocOpts struct {
	env        *install
	fetcher    dompdf.ResourceFetcher
	fontDir    string
	protocol   string
	baseHost   string
	encoding   string
	info       [][2]string
	encryption *encryptionRequest
}

func renderDocumentOpts(html []byte, config map[string]any, paper, canvasOps []any, o renderDocOpts) (*dompdf.Dompdf, error) {
	env := o.env
	opts := dompdf.NewOptions(env.rootDir)
	if err := opts.Set(config); err != nil {
		return nil, err
	}
	if o.fontDir != "" {
		opts.SetFontDir(o.fontDir)
		opts.SetFontCache(o.fontDir)
	}
	doc := dompdf.New(opts)
	if o.fetcher != nil {
		doc.SetResourceFetcher(o.fetcher)
	}
	doc.SetBasePath(env.basePath)
	if o.protocol != "" {
		doc.SetProtocol(o.protocol)
	}
	if o.baseHost != "" {
		doc.SetBaseHost(o.baseHost)
	}
	if paper != nil {
		size := any(nil)
		if len(paper) > 0 {
			size = paper[0]
		}
		orientation := "portrait"
		if len(paper) > 1 {
			orientation, _ = paper[1].(string)
		}
		doc.SetPaper(size, orientation)
	}
	doc.LoadHTML(html, o.encoding)
	for _, e := range o.info {
		doc.AddInfo(e[0], e[1])
	}
	doc.Render()
	applyCanvasOps(doc, canvasOps)
	if e := o.encryption; e != nil {
		doc.GetCanvas().PDF().SetEncryption(e.password, e.ownerPassword, e.permissions)
	}
	return doc, nil
}

// applyCanvasOps runs the fixture json "canvas" operations render.php applies
// after rendering: page_text and page_line.
func applyCanvasOps(doc *dompdf.Dompdf, ops []any) {
	canvas := doc.GetCanvas()
	for _, op := range ops {
		list, _ := op.([]any)
		if len(list) == 0 {
			continue
		}
		name, _ := list[0].(string)
		f := func(i int) float64 {
			if i < len(list) {
				v, _ := list[i].(float64)
				return v
			}
			return 0
		}
		s := func(i int) string {
			if i < len(list) {
				v, _ := list[i].(string)
				return v
			}
			return ""
		}
		col := func(i int) (r, g, b float64) {
			if i < len(list) {
				if arr, ok := list[i].([]any); ok {
					for k := 0; k < 3 && k < len(arr); k++ {
						v, _ := arr[k].(float64)
						switch k {
						case 0:
							r = v
						case 1:
							g = v
						case 2:
							b = v
						}
					}
				}
			}
			return
		}
		switch name {
		case "page_text":
			// The font is a family name, or [family, subtype] as the client's
			// getFontMetrics()->getFont() returns it.
			family, subtype := s(4), "normal"
			if pair, ok := elem(list, 4).([]any); ok && len(pair) == 2 {
				family, _ = pair[0].(string)
				subtype, _ = pair[1].(string)
			}
			font := doc.GetFontMetrics().Font(strPtr(family), subtype)
			r, g, b := col(6)
			canvas.PageText(f(1), f(2), s(3), deref(font), f(5), rgbColor(r, g, b), f(7), f(8), f(9))
		case "page_line":
			r, g, b := col(5)
			style := []float64{}
			if arr, ok := elem(list, 7).([]any); ok {
				for _, v := range arr {
					n, _ := v.(float64)
					style = append(style, n)
				}
			}
			canvas.PageLine(f(1), f(2), f(3), f(4), rgbColor(r, g, b), f(6), style)
		}
	}
}

// install locates the dompdf installation and the harness defaults.
type install struct {
	rootDir  string
	basePath string
}

// locateInstall finds the dompdf installation (lib/res/html.css): from the
// DOMPDF_GO_ROOT environment, next to the executable, or by walking up from
// the input file to the repository layout reference/vendor/dompdf/dompdf.
func locateInstall(input string) (*install, error) {
	env := &install{}
	if dir := os.Getenv("DOMPDF_GO_ROOT"); dir != "" {
		env.rootDir = dir
	} else if exe, err := os.Executable(); err == nil {
		if dir := findInstall(filepath.Dir(exe)); dir != "" {
			env.rootDir = dir
		}
	}
	if env.rootDir == "" {
		start := input
		if abs, err := filepath.Abs(start); err == nil {
			start = abs
		}
		if dir := findInstall(filepath.Dir(start)); dir != "" {
			env.rootDir = dir
		}
	}
	if env.rootDir == "" {
		if dir := findInstall(mustGetwd()); dir != "" {
			env.rootDir = dir
		}
	}
	if env.rootDir == "" {
		return nil, fmt.Errorf("dompdf installation not found (set DOMPDF_GO_ROOT)")
	}
	abs, _ := filepath.Abs(input)
	env.basePath = filepath.Dir(abs) + string(os.PathSeparator)
	return env, nil
}

func mustGetwd() string {
	dir, _ := os.Getwd()
	return dir
}

// findInstall walks up from dir looking for a dompdf installation: either a
// release layout (lib/res/html.css directly) or the repository layout
// (reference/vendor/dompdf/dompdf).
func findInstall(dir string) string {
	for {
		if _, err := os.Stat(filepath.Join(dir, "lib", "res", "html.css")); err == nil {
			return dir
		}
		if _, err := os.Stat(filepath.Join(dir, "reference", "vendor", "dompdf", "dompdf", "lib", "res", "html.css")); err == nil {
			return filepath.Join(dir, "reference", "vendor", "dompdf", "dompdf")
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// applyInstallDefaults fills the harness's fontDir/fontCache/chroot defaults
// into the option config, as render.php does with `$config += [...]` (existing
// keys win).
func applyInstallDefaults(config map[string]any, env *install) {
	if _, ok := config["fontDir"]; !ok {
		config["fontDir"] = referenceDir(env.rootDir)
	}
	if _, ok := config["fontCache"]; !ok {
		config["fontCache"] = referenceDir(env.rootDir)
	}
	if _, ok := config["chroot"]; !ok {
		config["chroot"] = []any{chrootFor(env.basePath)}
	}
}

// referenceDir is render.php's font directory: reference/fonts beside the
// repository's reference/vendor installation, else the installation's own
// lib/fonts.
func referenceDir(rootDir string) string {
	if strings.HasSuffix(filepath.ToSlash(rootDir), "reference/vendor/dompdf/dompdf") {
		base := filepath.Dir(filepath.Dir(filepath.Dir(rootDir)))
		return filepath.Join(base, "fonts")
	}
	return filepath.Join(rootDir, "lib", "fonts")
}

// chrootFor is render.php's chroot rule: the nearest "fixtures" directory
// above the input, else the input's directory.
func chrootFor(basePath string) string {
	dir := filepath.Clean(basePath)
	for d := dir; ; d = filepath.Dir(d) {
		if filepath.Base(d) == "fixtures" {
			return d
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	return dir
}

// runCLI is the flag-driven CLI of `dompdf render`.
func runCLI(args []string) int {
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	var (
		paper       = fs.String("paper", "", "paper size (letter, A4, ...)")
		paperBox    = fs.String("paper-box", "", "paper box as x1,y1,x2,y2 (overrides --paper)")
		orientation = fs.String("orientation", "portrait", "portrait or landscape")
		basePath    = fs.String("base-path", "", "base path for relative URLs")
		chroot      = fs.String("chroot", "", "chroot directory (repeat via commas)")
		root        = fs.String("root", "", "dompdf installation root")
		fontDir     = fs.String("font-dir", "", "font directory")
		fontCache   = fs.String("font-cache", "", "font cache directory")
		optionsFile = fs.String("options", "", "JSON file of dompdf options")
		requestFile = fs.String("request", "", "JSON file of a render request (the worker's render frame without html)")
		runs        = fs.Int("runs", 1, "render the document N times")
		stdin       = fs.Bool("stdin", false, "read the HTML from stdin")
		outFlag     = fs.String("o", "", "output file (- for stdout)")
		memLimit    = fs.String("memory-limit", "", "PHP memory_limit equivalent (image byte size limit)")
	)
	// Separate the dompdf option flags (--key=value / --key value) from the
	// known flags before flag.Parse sees them: every unknown flag is an option
	// name (the set() mapping of Options handles the normalisation).
	known := map[string]bool{
		"paper": true, "paper-box": true, "orientation": true, "base-path": true, "chroot": true,
		"root": true, "font-dir": true, "font-cache": true, "options": true, "request": true,
		"runs": true, "stdin": true, "o": true, "memory-limit": true,
	}
	attrs := map[string]string{}
	var flagArgs []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "--") {
			flagArgs = append(flagArgs, a)
			continue
		}
		body := strings.TrimPrefix(a, "--")
		key, val := body, ""
		hasVal := false
		if j := strings.IndexByte(body, '='); j >= 0 {
			key, val, hasVal = body[:j], body[j+1:], true
		}
		if known[key] {
			if !hasVal && i+1 < len(args) {
				flagArgs = append(flagArgs, a, args[i+1])
				i++
			} else {
				flagArgs = append(flagArgs, a)
			}
			continue
		}
		if !hasVal && i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
			val = args[i+1]
			i++
		}
		attrs[strings.ReplaceAll(key, "-", "_")] = val
	}
	fs.Usage = usage
	if err := fs.Parse(flagArgs); err != nil {
		return 2
	}
	positional := fs.Args()

	input := "-"
	output := "-"
	switch {
	case *stdin && len(positional) > 0:
		output = positional[0]
	case len(positional) >= 2:
		input, output = positional[0], positional[1]
	case len(positional) == 1:
		input = positional[0]
	}
	if *outFlag != "" {
		output = *outFlag
	}

	config := map[string]any{}
	if *optionsFile != "" {
		data, err := os.ReadFile(*optionsFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "dompdf:", err)
			return 1
		}
		if err := json.Unmarshal(data, &config); err != nil {
			fmt.Fprintln(os.Stderr, "dompdf:", err)
			return 1
		}
	}
	for k, v := range attrs {
		config[k] = coerceScalar(v)
	}
	// A request file carries the client's whole render: its options win over
	// the flags, and it adds paper, canvas, info, encryption and compress.
	req := renderRequest{compress: true}
	if *requestFile != "" {
		data, err := os.ReadFile(*requestFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "dompdf:", err)
			return 1
		}
		msg := map[string]any{}
		if err := json.Unmarshal(data, &msg); err != nil {
			fmt.Fprintln(os.Stderr, "dompdf:", err)
			return 1
		}
		req = parseRequest(msg)
		for k, v := range req.config {
			config[k] = v
		}
	}
	if *memLimit != "" {
		dompdf.MemoryLimit = *memLimit
	}
	if *chroot != "" {
		list := []any{}
		for _, c := range strings.Split(*chroot, ",") {
			list = append(list, strings.TrimSpace(c))
		}
		config["chroot"] = list
	}
	if *fontDir != "" {
		config["fontDir"] = *fontDir
	}
	if *fontCache != "" {
		config["fontCache"] = *fontCache
	}

	env, err := locateInstall(input)
	if err != nil && *root == "" {
		fmt.Fprintln(os.Stderr, "dompdf:", err)
		return 1
	}
	if *root != "" {
		env = &install{rootDir: *root, basePath: mustGetwd() + string(os.PathSeparator)}
	}
	if *basePath != "" {
		env.basePath = *basePath
	}
	if req.basePath != "" {
		env.basePath = req.basePath
	}

	var html []byte
	if input == "-" {
		html, err = readAll(os.Stdin)
	} else {
		html, err = os.ReadFile(input)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "dompdf:", err)
		return 1
	}

	var pdfBytes []byte
	for i := 0; i < *runs; i++ {
		paperPair := paperArg(*paper, *paperBox, *orientation)
		if req.paper != nil {
			paperPair = req.paper
		}
		opts := renderDocOpts{env: env, protocol: req.protocol, baseHost: req.baseHost, encoding: req.encoding, info: req.info, encryption: req.encryption}
		doc, err := renderDocumentOpts(html, config, paperPair, req.canvas, opts)
		if err != nil {
			fmt.Fprintln(os.Stderr, "dompdf:", err)
			return 1
		}
		pdfBytes = doc.Output(req.compress)
	}

	if output == "-" {
		if _, err := os.Stdout.Write(pdfBytes); err != nil {
			fmt.Fprintln(os.Stderr, "dompdf:", err)
			return 1
		}
		return 0
	}
	if err := os.WriteFile(output, pdfBytes, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "dompdf:", err)
		return 1
	}
	return 0
}

// paperArg turns the CLI's paper flags into the renderDocument paper pair:
// a paper box (--paper-box=x1,y1,x2,y2) or a paper name with an orientation.
func paperArg(paper, box, orientation string) []any {
	if box != "" {
		var nums []any
		for _, part := range strings.Split(box, ",") {
			f, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
			if err != nil {
				return nil
			}
			nums = append(nums, f)
		}
		return []any{nums, orientation}
	}
	if paper == "" {
		return nil
	}
	return []any{paper, orientation}
}

// coerceScalar turns a CLI string into the typed value set() expects.
func coerceScalar(s string) any {
	switch strings.ToLower(s) {
	case "true":
		return true
	case "false":
		return false
	}
	if i, err := strconv.Atoi(s); err == nil {
		return i
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f
	}
	return s
}
