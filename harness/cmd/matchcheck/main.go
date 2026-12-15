// Command matchcheck compares the Go selector matcher (css package) with
// dompdf's XPath selector matching: it extracts every selector of the corpus
// (each <style> block and <link rel=stylesheet> file of every fixture, the
// standalone files of fixtures/features/css/ and the UA stylesheet
// lib/res/html.css), loads every fixture with html.Load, runs the matcher over
// every element and diffs the matched sets against reference/match.php, which
// evaluates the same selectors with DOMXPath over the fixture Dompdf::loadHtml
// builds. Each selector runs in both selectorToXpath passes, as
// Stylesheet::apply_styles does. It exits non-zero on any difference. This is
// part of the M7 done condition (computed styles per element).
//
//	go run ./harness/cmd/matchcheck [-filter]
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
	"github.com/onpaysb/dompdf-go/html"
)

func main() {
	filter := ""
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		filter = os.Args[1]
	}
	root := fixtures.Root()
	rootDir := filepath.Join(root, "reference", "vendor", "dompdf", "dompdf")
	chrootDir := filepath.Join(root, "fixtures")
	htmlCSS := filepath.Join(rootDir, "lib", "res", "html.css")

	// The selector pool: every distinct selector of the corpus, in first-seen
	// order, plus the adversarial battery below.
	pool := collectSelectors(root, rootDir, chrootDir, htmlCSS)
	for _, sel := range extraSelectors {
		pool = append(pool, sel)
	}

	files, err := fixtures.Find(root, filter)
	if err != nil {
		panic(err)
	}

	tmp, err := os.MkdirTemp("", "dompdf-matchcheck")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)

	type job struct {
		Name      string   `json:"name"`
		HTML      string   `json:"html"`
		Selectors []string `json:"selectors"`
	}
	jobs := make([]job, 0, len(files))
	for _, rel := range files {
		jobs = append(jobs, job{
			Name:      rel,
			HTML:      filepath.ToSlash(filepath.Join(root, filepath.FromSlash(rel))),
			Selectors: pool,
		})
	}

	// One PHP invocation per batch of fixtures, the whole selector pool on each.
	const batch = 32
	want := map[string]string{}
	for start := 0; start < len(jobs); start += batch {
		end := start + batch
		if end > len(jobs) {
			end = len(jobs)
		}
		mb, err := json.Marshal(jobs[start:end])
		if err != nil {
			panic(err)
		}
		manifestPath := filepath.Join(tmp, fmt.Sprintf("manifest%d.json", start))
		if err := os.WriteFile(manifestPath, mb, 0o644); err != nil {
			panic(err)
		}
		args := append(append([]string{}, fixtures.PHPArgs...), filepath.Join(root, "reference", "match.php"),
			filepath.ToSlash(manifestPath))
		cmd := exec.Command("php", args...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			fmt.Fprintf(os.Stderr, "php match.php failed: %v\n%s\n", err, stderr.String())
			os.Exit(1)
		}
		for name, lines := range splitFixtures(string(out)) {
			want[name] = lines
		}
	}

	got := runGo(root, pool, files)

	ok, failed := compare(want, got)
	fmt.Printf("%d lines equal, %d differ, %d fixture/selector pairs over %d fixtures and %d selectors\n",
		ok, failed, len(files)*len(pool), len(files), len(pool))
	if failed > 0 {
		os.Exit(1)
	}
}

// collectSelectors returns every distinct selector of the corpus, parsed with
// the css package like the Go stylesheet parser does.
func collectSelectors(root, rootDir, chrootDir, htmlCSS string) []string {
	seen := map[string]bool{}
	var pool []string
	add := func(sel string) {
		if !seen[sel] {
			seen[sel] = true
			pool = append(pool, sel)
		}
	}

	for _, j := range collectSheets(root, chrootDir, htmlCSS) {
		s := css.New(sheetConfig(rootDir, chrootDir, j.Base))
		s.LoadCSS(j.Text, j.Origin)
		for _, key := range s.StyleOrder() {
			for _, r := range s.Styles()[key] {
				add(r.Selector)
			}
		}
	}
	return pool
}

func sheetConfig(rootDir, chrootDir, basePath string) css.Config {
	opts := dompdf.NewOptions(rootDir)
	opts.SetChroot([]string{chrootDir})
	allowed := map[string][]css.ProtocolRule{}
	for protocol, protocolRules := range opts.AllowedProtocols() {
		for _, rule := range protocolRules {
			r := rule
			allowed[protocol] = append(allowed[protocol], func(uri string) (bool, string) { return r(uri) })
		}
	}
	return css.Config{
		Protocol:         "file://",
		Host:             "",
		BasePath:         filepath.ToSlash(basePath) + "/",
		Chroot:           []string{chrootDir},
		DefaultMediaType: "print",
		DPI:              96,
		PaperWidth:       612,
		PaperHeight:      792,
		RootDir:          rootDir,
		AllowedProtocols: allowed,
		RegisterFont:     func(ff css.FontFace, src css.FontSource) bool { return false },
	}
}

// sheetJob is one stylesheet text of the corpus, named like its place in it.
type sheetJob struct {
	Name   string
	Origin css.Origin
	Base   string
	Text   string
}

// collectSheets finds every stylesheet text of the corpus: each <style> block
// and each <link rel=stylesheet> file of every fixture, with the media and rel
// acceptance of Dompdf::processHtml; the standalone files of fixtures/features/
// css/; and lib/res/html.css as the UA stylesheet.
func collectSheets(root, chrootDir, htmlCSS string) []sheetJob {
	var jobs []sheetJob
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
				jobs = append(jobs, sheetJob{
					Name:   fmt.Sprintf("%s#style%d", rel, sheet.index),
					Origin: css.OrigAuthor,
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
				jobs = append(jobs, sheetJob{
					Name:   fmt.Sprintf("%s#link:%s", rel, href),
					Origin: css.OrigAuthor,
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
			jobs = append(jobs, sheetJob{
				Name:   "features/css/" + name,
				Origin: css.OrigAuthor,
				Base:   cssDir,
				Text:   string(data),
			})
		}
	}

	data, err := os.ReadFile(htmlCSS)
	if err != nil {
		panic(err)
	}
	jobs = append(jobs, sheetJob{
		Name:   "html.css",
		Origin: css.OrigUA,
		Base:   filepath.Dir(htmlCSS),
		Text:   string(data),
	})
	return jobs
}

// runGo builds the matcher dump of every fixture: one "sel" record per fixture
// selector, the shape of reference/match.php.
func runGo(root string, pool []string, files []string) map[string]string {
	out := map[string]string{}
	var b strings.Builder
	sheet := &css.Stylesheet{}
	for _, rel := range files {
		b.Reset()
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			panic(err)
		}
		doc := html.Load(src, "")

		order := css.ElementOrder(doc)
		index := map[int32]int{}
		for i, n := range order {
			index[n] = i
		}

		for _, sel := range pool {
			q1 := sheet.SelectorToXpath(sel, true)
			q2 := sheet.SelectorToXpath(sel, false)
			if q1 == nil || q2 == nil {
				line(&b, "sel", sel, "none", "none", "none", "none")
				continue
			}
			fields := []string{"sel", sel}

			// The first pass: the matcher over every element, as apply_styles
			// matches the base query. For selectors with pseudo-elements the
			// same set must come out of the second-pass selector via BaseQuery,
			// which the cascade's Matches uses.
			if _, ok := css.EvalQuery(doc, q1.Query); !ok {
				fields = append(fields, q1.Query, "invalid")
			} else {
				var matched []string
				for _, n := range order {
					if q1.Matches(doc, n) {
						matched = append(matched, fmt.Sprintf("%d:%s", index[n], doc.Nodes[n].Name))
					}
				}
				if q2.BaseQuery() != q1.Query {
					matched = append(matched, "!!BaseQuery!=first-pass query")
				}
				fields = append(fields, q1.Query, strings.Join(matched, ","))
			}

			// The second pass: the query with the generated-content steps.
			nodes, ok := css.EvalQuery(doc, q2.Query)
			if !ok {
				fields = append(fields, q2.Query, "invalid")
			} else {
				matched := make([]string, 0, len(nodes))
				for _, n := range nodes {
					matched = append(matched, fmt.Sprintf("%d:%s", index[n], doc.Nodes[n].Name))
				}
				fields = append(fields, q2.Query, strings.Join(matched, ","))
			}

			line(&b, fields...)
		}
		out[rel] = b.String()
	}
	return out
}

// splitFixtures splits match.php's output into one string per "fixture" record.
func splitFixtures(out string) map[string]string {
	fixtures := map[string]string{}
	name := ""
	var b strings.Builder
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "fixture\t") {
			if name != "" {
				fixtures[name] = b.String()
			}
			b.Reset()
			name = strings.TrimPrefix(line, "fixture\t")
			continue
		}
		if line == "" && name == "" {
			continue
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	if name != "" {
		fixtures[name] = b.String()
	}
	return fixtures
}

// compare diffs the per-fixture dumps record by record.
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
				os.WriteFile(filepath.Join("out", "matchcheck-"+safe+".php.txt"), []byte(want[name]), 0o644)
				os.WriteFile(filepath.Join("out", "matchcheck-"+safe+".go.txt"), []byte(got[name]), 0o644)
			}
			if diffs <= 3 {
				fmt.Printf("%s record %d:\n    PHP: %.300q\n    Go:  %.300q\n", name, i+1, a, b)
			}
		}
		if diffs > 3 {
			fmt.Printf("%s: %d differing records\n", name, diffs)
		}
	}
	return ok, failed
}

// line writes a tab-separated record with the escaping of reference/match.php.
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

// extraSelectors is an adversarial battery beyond the corpus selectors, run on
// every fixture: the selector classes whose generated XPath is quirky (the
// `//*` root fallback, false() pseudo-classes, `:not` and `::marker` returning
// null, the `|=` rtrim, the `$=` byte count, broken literals, byte-truncated
// multibyte tokens, leading combinators). Duplicates of corpus selectors are
// harmless; they just run twice.
var extraSelectors = []string{
	"",
	"#foo", ".a", "[title]", "*", "p", "html", "p q",
	":root", ":first-child", ":last-child", ":only-child", ":empty",
	":first-of-type", ":last-of-type", ":only-of-type",
	"#foo:first-of-type", ".a:first-of-type", "p:first-of-type",
	":link", ":any-link", ":visited", ":hover", ":active", ":focus", ":focus-visible",
	":checked", ":disabled", ":enabled", "input:checked", "input:disabled",
	":not(p)", "p:target", "p:lang(en)", "p:matches(a, b)", "p:matches()", "p:matches(div)",
	"p:nth-child(odd)", "p:nth-child(even)", "p:nth-child(2)", "p:nth-child(0)",
	"p:nth-child(2n)", "p:nth-child(n)", "p:nth-child(2n+1)", "p:nth-child(-n+3)",
	"p:nth-child(3n-1)", "p:nth-child(-2n)", "p:nth-child(0n+2)", "p:nth-child(0n)",
	"p:nth-child(bad)", "p:nth-child()", "p:nth-child(2", "p:nth-child( 2n + 1 )",
	"p:nth-child(+3)", "p:nth-child(2-)", "p:nth-child(n-)",
	"p:nth-last-child(2)", "p:nth-last-child(odd)",
	"p:nth-of-type(2)", "p:nth-of-type(odd)", "p:nth-of-type(  )",
	"p:nth-last-of-type(2)", "span:nth-of-type(2n+1)", "div:nth-of-type(1)",
	"[class~=\"a\"]", "[class~=\"\"]", "[class~=\"a b\"]", "[class~=\"a-b\"]",
	"[lang|=\"en\"]", "[lang|=\"\"]", "[lang|=\"-\"]", "[lang|=\"or\"]",
	"[lang|=\"x-or\"]", "[lang|=\"or-\"]", "[lang|=\"r o\"]", "[lang|=\"oo\"]",
	"[href^=\"https\"]", "[href^=\"\"]", "[href$=\".pdf\"]", "[href$=\"\"]",
	"[href*=\"mid\"]", "[href*=\"\"]", "[href*=\"a b\"]",
	"[href=\"\"]", "[href]", "[HREF]", "[href =\"x\"]", "[ title ]",
	"[title=\"a\\\"b\"]", "[title='a\"b']", "[title=\"a'b\"]", ".a'b",
	"[title~=\"a b\"]", "[title$=\"\\e9\"]", "[title=\"\\e9\"]",
	"p::before", "p::after", "p:before", "p:after", "::before", "::after",
	"p::first-line", "p::first-letter", "p::marker", "li::marker",
	"p::before::after", "p::before > [before]", "> [before]", "p::before p",
	"p b", "p > b", "p + b", "p ~ b", "+ b", "~ b", "> b", "* + *", "* ~ *",
	"p + b + i", "p ~ b ~ i", "p > b > i",
	".\\61 bc", ".a.b", ".a .b",
	"p\u00fc", "p\u00fc b", ".caf\u00e9", "[href$=\"\u00e9\"]", "[data=\"\u00e9\"]", ".a\u00fc",
	" p", "  p  ", "p:nth-of-type(2) ",
}
