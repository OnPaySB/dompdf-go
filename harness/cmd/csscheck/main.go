// Command csscheck compares the Go CSS parser (css package) with dompdf's
// Css/Stylesheet parsing: it extracts every stylesheet from the fixture corpus
// plus the UA stylesheet (lib/res/html.css), runs both implementations on each
// stylesheet text and diffs the dumps from reference/rules.php and the Go run.
// It exits non-zero on any difference. This is the M6 done condition (parsed
// rule list: selector, origin, specificity, declarations).
//
//	go run ./harness/cmd/csscheck [-filter]
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/onpaysb/dompdf-go/css"
	"github.com/onpaysb/dompdf-go/dompdf"
	"github.com/onpaysb/dompdf-go/harness/fixtures"
)

// collectJobs finds every stylesheet text of the corpus: each <style> block and
// each <link rel=stylesheet> file of every fixture, with the media and rel
// acceptance of Dompdf::processHtml; the standalone files of fixtures/features/
// css/; and lib/res/html.css as the UA stylesheet.
func collectJobs(root, chrootDir, rootDir, htmlCSS string) []job {
	var jobs []job
	acceptedMedia := append([]string{}, css.AcceptedGenericMediaTypes...)
	acceptedMedia = append(acceptedMedia, "print")

	files, err := fixtures.Find(root, "")
	if err != nil {
		panic(err)
	}
	for _, rel := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		data, err := os.ReadFile(path)
		if err != nil {
			panic(err)
		}
		base := filepath.Dir(path)
		for _, sheet := range extractStylesheets(string(data)) {
			switch sheet.kind {
			case "style":
				if sheet.media != "" && !containsString(acceptedMedia, sheet.media) {
					continue
				}
				jobs = append(jobs, job{
					Name:   fmt.Sprintf("%s#style%d", rel, sheet.index),
					Origin: int(css.OrigAuthor),
					Base:   base,
					Text:   sheet.text,
				})
			case "link":
				if !linkAccepted(sheet.attrs) {
					continue
				}
				href := strings.SplitN(strings.SplitN(sheet.attrs["href"], "#", 2)[0], "?", 2)[0]
				if href == "" || strings.Contains(href, "://") || strings.HasPrefix(href, "data:") {
					continue
				}
				linkPath := filepath.Join(base, filepath.FromSlash(href))
				linkData, err := os.ReadFile(linkPath)
				if err != nil {
					continue
				}
				jobs = append(jobs, job{
					Name:   fmt.Sprintf("%s#link:%s", rel, href),
					Origin: int(css.OrigAuthor),
					Base:   filepath.Dir(linkPath),
					Text:   string(linkData),
				})
			}
		}
	}

	cssDir := filepath.Join(root, "fixtures", "features", "css")
	entries, err := os.ReadDir(cssDir)
	if err == nil {
		var names []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".css") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, name := range names {
			data, err := os.ReadFile(filepath.Join(cssDir, name))
			if err != nil {
				panic(err)
			}
			jobs = append(jobs, job{
				Name:   "features/css/" + name,
				Origin: int(css.OrigAuthor),
				Base:   cssDir,
				Text:   string(data),
			})
		}
	}

	data, err := os.ReadFile(htmlCSS)
	if err != nil {
		panic(err)
	}
	jobs = append(jobs, job{
		Name:   "html.css",
		Origin: int(css.OrigUA),
		Base:   filepath.Dir(htmlCSS),
		Text:   string(data),
	})
	return jobs
}

// linkAccepted applies the rel and media checks of Dompdf::processHtml to a
// <link> tag's attributes.
func linkAccepted(attrs map[string]string) bool {
	rel := attrs["rel"]
	typ := attrs["type"]
	if !strings.Contains(strings.ToLower(rel), "stylesheet") && strings.ToLower(typ) != "text/css" {
		return false
	}
	if strings.Contains(strings.ToLower(rel), "alternate") {
		return false
	}
	media := attrs["media"]
	if media == "" {
		return true
	}
	acceptedMedia := append([]string{}, css.AcceptedGenericMediaTypes...)
	acceptedMedia = append(acceptedMedia, "print")
	for _, t := range strings.FieldsFunc(media, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == ',' || r == '\v'
	}) {
		if containsString(acceptedMedia, strings.ToLower(phpTrimWS(t))) {
			return true
		}
	}
	return false
}

func phpTrimWS(s string) string {
	return strings.Trim(s, " \t\n\r\x00\x0B")
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// sheet is one extracted stylesheet: a <style> block or a <link> reference.
type sheet struct {
	kind  string // "style" or "link"
	index int
	media string
	attrs map[string]string
	text  string
}

// extractStylesheets finds <style> blocks and <link> tags in a document, in
// document order. The style text is the raw element content (the HTML5 parser
// keeps comments inside <style> as text).
func extractStylesheets(html string) []sheet {
	var out []sheet
	styleIndex := 0
	lower := strings.ToLower(html)
	for pos := 0; pos < len(lower); {
		si := strings.Index(lower[pos:], "<style")
		li := strings.Index(lower[pos:], "<link")
		if si < 0 && li < 0 {
			break
		}
		if si < 0 || (li >= 0 && li < si) {
			// <link ...>
			start := pos + li
			end := strings.IndexByte(html[start:], '>')
			if end < 0 {
				break
			}
			attrs := parseAttrs(html[start+5 : start+end])
			out = append(out, sheet{kind: "link", attrs: attrs, media: attrs["media"]})
			pos = start + end + 1
			continue
		}
		start := pos + si
		openEnd := strings.IndexByte(html[start:], '>')
		if openEnd < 0 {
			break
		}
		closeStart := strings.Index(lower[start:], "</style")
		if closeStart < 0 {
			break
		}
		closeEnd := strings.IndexByte(html[start+closeStart:], '>')
		if closeEnd < 0 {
			break
		}
		attrs := parseAttrs(html[start+6 : start+openEnd])
		out = append(out, sheet{
			kind:  "style",
			index: styleIndex,
			media: attrs["media"],
			attrs: attrs,
			text:  html[start+openEnd+1 : start+closeStart],
		})
		styleIndex++
		pos = start + closeStart + closeEnd + 1
	}
	return out
}

// parseAttrs parses the attributes of a tag into a lowercased-name map.
func parseAttrs(s string) map[string]string {
	attrs := map[string]string{}
	for i := 0; i < len(s); {
		for i < len(s) && isSpace(s[i]) {
			i++
		}
		start := i
		for i < len(s) && !isSpace(s[i]) && s[i] != '=' {
			i++
		}
		name := strings.ToLower(s[start:i])
		for i < len(s) && isSpace(s[i]) {
			i++
		}
		value := ""
		if i < len(s) && s[i] == '=' {
			i++
			for i < len(s) && isSpace(s[i]) {
				i++
			}
			if i < len(s) && (s[i] == '"' || s[i] == '\'') {
				q := s[i]
				i++
				vStart := i
				for i < len(s) && s[i] != q {
					i++
				}
				value = s[vStart:i]
				if i < len(s) {
					i++
				}
			} else {
				vStart := i
				for i < len(s) && !isSpace(s[i]) {
					i++
				}
				value = s[vStart:i]
			}
		}
		if name != "" && name != "/" {
			if _, ok := attrs[name]; !ok {
				attrs[name] = value
			}
		}
	}
	return attrs
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f'
}

// job is one stylesheet text to parse, named like its place in the corpus.
type job struct {
	Name   string `json:"name"`
	Origin int    `json:"origin"`
	Base   string `json:"base"`
	CSS    string `json:"css"` // file holding the stylesheet text
	Text   string `json:"-"`
}

func main() {
	filter := ""
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		filter = os.Args[1]
	}
	root := fixtures.Root()
	rootDir := filepath.Join(root, "reference", "vendor", "dompdf", "dompdf")
	chrootDir := filepath.Join(root, "fixtures")
	htmlCSS := filepath.Join(rootDir, "lib", "res", "html.css")

	jobs := collectJobs(root, chrootDir, rootDir, htmlCSS)
	var kept []job
	for _, j := range jobs {
		if filter == "" || strings.Contains(j.Name, filter) {
			kept = append(kept, j)
		}
	}
	jobs = kept

	tmp, err := os.MkdirTemp("", "dompdf-csscheck")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)

	manifest := make([]map[string]any, 0, len(jobs))
	for i := range jobs {
		path := filepath.Join(tmp, fmt.Sprintf("sheet%d.css", i))
		if err := os.WriteFile(path, []byte(jobs[i].Text), 0o644); err != nil {
			panic(err)
		}
		jobs[i].CSS = path
		manifest = append(manifest, map[string]any{
			"name": jobs[i].Name, "origin": jobs[i].Origin,
			"base": filepath.ToSlash(jobs[i].Base) + "/", "css": filepath.ToSlash(path),
		})
	}
	manifestPath := filepath.Join(tmp, "manifest.json")
	mb, err := json.Marshal(manifest)
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(manifestPath, mb, 0o644); err != nil {
		panic(err)
	}

	want := runPHP(root, rootDir, tmp, chrootDir, manifestPath)
	got := runGo(rootDir, chrootDir, jobs)

	ok, failed := compare(want, got)
	fmt.Printf("%d lines equal, %d differ, %d stylesheets\n", ok, failed, len(jobs))
	if failed > 0 {
		os.Exit(1)
	}
}

func runPHP(root, rootDir, fontDir, chrootDir, manifestPath string) map[string]string {
	args := append(append([]string{}, fixtures.PHPArgs...), filepath.Join(root, "reference", "rules.php"),
		filepath.ToSlash(rootDir), filepath.ToSlash(fontDir), filepath.ToSlash(chrootDir), filepath.ToSlash(manifestPath))
	cmd := exec.Command("php", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "php rules.php failed: %v\n%s\n", err, stderr.String())
		os.Exit(1)
	}
	return splitSheets(string(out))
}

func runGo(rootDir, chrootDir string, jobs []job) map[string]string {
	opts := dompdf.NewOptions(rootDir)
	opts.SetChroot([]string{chrootDir})
	allowed := map[string][]css.ProtocolRule{}
	for protocol, protocolRules := range opts.AllowedProtocols() {
		for _, rule := range protocolRules {
			r := rule
			allowed[protocol] = append(allowed[protocol], func(uri string) (bool, string) { return r(uri) })
		}
	}

	out := map[string]string{}
	var b strings.Builder
	for _, j := range jobs {
		b.Reset()
		s := css.New(css.Config{
			Protocol:         "file://",
			Host:             "",
			BasePath:         filepath.ToSlash(j.Base) + "/",
			Chroot:           []string{chrootDir},
			DefaultMediaType: "print",
			DPI:              96,
			PaperWidth:       612,
			PaperHeight:      792,
			RootDir:          rootDir,
			AllowedProtocols: allowed,
			RegisterFont:     func(ff css.FontFace, src css.FontSource) bool { return false },
		})
		s.LoadCSS(j.Text, css.Origin(j.Origin))
		dumpSheet(&b, s)
		out[j.Name] = b.String()
	}
	return out
}

// splitSheets splits rules.php's output into one string per "sheet" record.
func splitSheets(out string) map[string]string {
	sheets := map[string]string{}
	name := ""
	var b strings.Builder
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "sheet\t") {
			if name != "" {
				sheets[name] = b.String()
			}
			b.Reset()
			name = strings.TrimPrefix(line, "sheet\t")
			continue
		}
		if line == "" && name == "" {
			continue
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	if name != "" {
		sheets[name] = b.String()
	}
	return sheets
}

// compare diffs the per-sheet dumps line by line.
func compare(want, got map[string]string) (ok, failed int) {
	names := make([]string, 0, len(want))
	for name := range want {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		wl := strings.Split(want[name], "\n")
		gl := strings.Split(got[name], "\n")
		diffs := 0
		for i := 0; i < len(wl) || i < len(gl); i++ {
			var a, b string
			if i < len(wl) {
				a = wl[i]
			}
			if i < len(gl) {
				b = gl[i]
			}
			if a == b {
				if a != "" {
					ok++
				}
				continue
			}
			failed++
			diffs++
			if diffs == 1 {
				safe := strings.NewReplacer("/", "_", "\\", "_", ":", "_").Replace(name)
				os.MkdirAll("out", 0o755)
				os.WriteFile(filepath.Join("out", "csscheck-"+safe+".php.txt"), []byte(want[name]), 0o644)
				os.WriteFile(filepath.Join("out", "csscheck-"+safe+".go.txt"), []byte(got[name]), 0o644)
			}
			if diffs <= 3 {
				fmt.Printf("%s line %d:\n    PHP: %.300q\n    Go:  %.300q\n", name, i+1, a, b)
			}
		}
		if diffs > 3 {
			fmt.Printf("%s: %d differing lines\n", name, diffs)
		}
	}
	return ok, failed
}

// dumpSheet renders one parsed stylesheet like reference/rules.php does.
func dumpSheet(w *strings.Builder, s *css.Stylesheet) {
	blobs, order := s.Blobs()
	for _, hash := range order {
		line(w, "blob", hash, blobs[hash])
	}
	for _, key := range s.StyleOrder() {
		for _, r := range s.Styles()[key] {
			queryStr, pseudoStr := "-", "-"
			if q := s.SelectorToXpath(r.Selector, false); q != nil {
				queryStr = q.Query
				pseudoStr = strings.Join(q.PseudoElements, ",")
			}
			line(w, "rule", r.Selector, fmt.Sprintf("%d", r.Origin), fmt.Sprintf("%08x", r.Specificity),
				mediaStr(r.Media), queryStr, pseudoStr, declsStr(*r.Decls))
		}
	}
	for _, p := range s.PageRules() {
		line(w, "page", p.Key, declsStr(p.Decls))
	}
	for _, ff := range s.FontFaces() {
		line(w, "ff", declsStr(ff.Descriptors))
		for _, src := range ff.Sources {
			line(w, "ffsrc", src.URI, src.Format, src.Path)
		}
	}
}

func declsStr(decls []css.Declaration) string {
	parts := make([]string, 0, len(decls))
	for _, d := range decls {
		imp := "0"
		if d.Important {
			imp = "1"
		}
		parts = append(parts, d.Property+"\x1f"+d.Value+"\x1f"+imp)
	}
	return strings.Join(parts, "\x1e")
}

func mediaStr(groups []css.MediaQueryGroup) string {
	gs := make([]string, 0, len(groups))
	for _, group := range groups {
		triples := make([]string, 0, len(group))
		for _, mq := range group {
			value := "N"
			if mq.Value != nil {
				value = "S" + *mq.Value
			}
			triples = append(triples, mq.Feature+"\x1f"+mq.Operator+"\x1f"+value)
		}
		gs = append(gs, strings.Join(triples, "\x1f"))
	}
	return strings.Join(gs, "\x1e")
}

// line writes a tab-separated record with the escaping of reference/rules.php.
func line(w *strings.Builder, fields ...string) {
	for i, f := range fields {
		if i > 0 {
			w.WriteByte('\t')
		}
		w.WriteString(esc(f))
	}
	w.WriteByte('\n')
}

func esc(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\t", "\\t")
	s = strings.ReplaceAll(s, "\n", "\\n")
	s = strings.ReplaceAll(s, "\r", "\\r")
	s = strings.ReplaceAll(s, "\x1e", "\\x1e")
	s = strings.ReplaceAll(s, "\x1f", "\\x1f")
	return s
}
