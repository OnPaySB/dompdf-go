// Command stylecheck compares the Go style package (the M7 property system)
// with dompdf's Css/Style.php: it extracts every CSS declaration of the fixture
// corpus (each <style> block, each linked stylesheet and each inline style
// attribute), feeds each declaration individually and as blocks through
// Style::set_prop and the Go style package, adds crafted edge cases and
// AttributeTranslator runs over the fixtures, and diffs the dumps from
// reference/styles.php and the Go run. It exits non-zero on any difference.
//
//	go run ./harness/cmd/stylecheck [-filter]
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/onpaysb/dompdf-go/dompdf"
	"github.com/onpaysb/dompdf-go/font"
	"github.com/onpaysb/dompdf-go/harness/fixtures"
	"github.com/onpaysb/dompdf-go/html"
	"github.com/onpaysb/dompdf-go/pdf"
	"github.com/onpaysb/dompdf-go/style"
)

// decl is one declaration as Stylesheet::_parse_properties feeds it to
// Style::set_prop.
type decl struct {
	Prop      string
	Value     string
	Important bool
	Clear     bool
}

// job is one style or attribute-translation case.
type job struct {
	Name    string
	Type    string // "style" or "attr"
	Base    string
	HTML    string
	RemRoot string // "self", "parent" or "" (no tree)
	Parent  []decl
	Merge   [][]decl
	Decls   []decl
}

func main() {
	filter := ""
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		filter = os.Args[1]
	}
	root := fixtures.Root()
	rootDir := filepath.Join(root, "reference", "vendor", "dompdf", "dompdf")
	chrootDir := filepath.Join(root, "fixtures")
	fontDir := filepath.Join(root, "out", "stylecheck-fonts")

	jobs := collectJobs(root)

	tmp, err := os.MkdirTemp("", "dompdf-stylecheck")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)

	jobs = append(jobs, craftedJobs(root, tmp)...)

	var kept []job
	for _, j := range jobs {
		if filter == "" || strings.Contains(j.Name, filter) {
			kept = append(kept, j)
		}
	}
	jobs = kept

	manifest := make([]map[string]any, 0, len(jobs))
	for _, j := range jobs {
		m := map[string]any{"name": j.Name, "type": j.Type}
		if j.Type == "attr" {
			m["html"] = filepath.ToSlash(j.HTML)
		} else {
			m["base"] = filepath.ToSlash(j.Base) + "/"
			if j.RemRoot != "" {
				m["rem_root"] = j.RemRoot
			}
			if len(j.Parent) > 0 {
				m["parent"] = declsJSON(j.Parent)
			}
			if len(j.Merge) > 0 {
				blocks := []any{}
				for _, b := range j.Merge {
					blocks = append(blocks, declsJSON(b))
				}
				m["merge"] = blocks
			}
			m["decls"] = declsJSON(j.Decls)
		}
		manifest = append(manifest, m)
	}
	manifestPath := filepath.Join(tmp, "manifest.json")
	mb, err := json.Marshal(manifest)
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(manifestPath, mb, 0o644); err != nil {
		panic(err)
	}

	wipe(fontDir)
	want := runPHP(root, rootDir, fontDir, chrootDir, manifestPath)
	wipe(fontDir)
	got := runGo(rootDir, fontDir, chrootDir, jobs)

	wl, gl := strings.Split(want, "\n"), strings.Split(got, "\n")
	ok, failed, diffs := 0, 0, 0
	jobName := ""
	nDecl, nBlock, nAttr, nCrafted := 0, 0, 0, 0
	for _, j := range jobs {
		switch {
		case strings.HasPrefix(j.Name, "crafted/"):
			nCrafted++
		case j.Type == "attr":
			nAttr++
		case strings.Contains(j.Name, "#decl:"):
			nDecl++
		default:
			nBlock++
		}
	}
	for i := 0; i < len(wl) || i < len(gl); i++ {
		var a, b string
		if i < len(wl) {
			a = wl[i]
		}
		if i < len(gl) {
			b = gl[i]
		}
		if strings.HasPrefix(a, "job\t") {
			jobName = strings.TrimPrefix(a, "job\t")
		}
		if a == b {
			if a != "" {
				ok++
			}
			continue
		}
		failed++
		if diffs == 0 {
			os.MkdirAll("out", 0o755)
			os.WriteFile(filepath.Join("out", "stylecheck.php.txt"), []byte(want), 0o644)
			os.WriteFile(filepath.Join("out", "stylecheck.go.txt"), []byte(got), 0o644)
		}
		if diffs < 20 {
			fmt.Printf("[%s] line %d:\n    PHP: %.300q\n    Go:  %.300q\n", jobName, i+1, a, b)
			diffs++
		}
	}
	fmt.Printf("%d lines equal, %d differ, %d jobs (%d declarations, %d blocks, %d attr, %d crafted)",
		ok, failed, len(jobs), nDecl, nBlock, nAttr, nCrafted)
	if pcreSkipped > 0 {
		fmt.Printf("; %d declarations skipped (known deviation: url() over PHP's regex budget)", pcreSkipped)
	}
	fmt.Println()
	if failed > 0 {
		os.Exit(1)
	}
}

func wipe(dir string) {
	os.MkdirAll(dir, 0o755)
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		os.RemoveAll(filepath.Join(dir, e.Name()))
	}
}

func declsJSON(ds []decl) []any {
	out := make([]any, 0, len(ds))
	for _, d := range ds {
		imp := 0
		if d.Important {
			imp = 1
		}
		entry := []any{d.Prop, d.Value, imp}
		if d.Clear {
			entry = append(entry, 1)
		}
		out = append(out, entry)
	}
	return out
}

func runPHP(root, rootDir, fontDir, chrootDir, manifestPath string) string {
	args := append(append([]string{}, fixtures.PHPArgs...), filepath.Join(root, "reference", "styles.php"),
		rootDir, fontDir, chrootDir, manifestPath)
	cmd := exec.Command("php", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "php styles.php failed: %v\n%s\n", err, stderr.String())
		os.Exit(1)
	}
	return string(out)
}

func runGo(rootDir, fontDir, chrootDir string, jobs []job) string {
	opts := dompdf.NewOptions(rootDir)
	opts.SetFontDir(fontDir)
	opts.SetFontCache(fontDir)
	opts.SetChroot([]string{chrootDir})
	canvas := pdf.NewCanvas([4]float64{0, 0, 612, 792}, pdf.CanvasOptions{
		FontCache:       fontDir,
		TempDir:         os.TempDir(),
		FontSubsetting:  true,
		FontHeightRatio: 1.2,
	})
	m := font.NewMetrics(canvas, opts)
	allowed := opts.StyleProtocols()

	var b strings.Builder
	// One PHP process runs every job, so its static length cache carries over
	// from job to job (the rem-cached jobs test that). Documents have a cache
	// each; here the jobs share the one of this config.
	shared := &style.Config{
		DPI:              96,
		DefaultFont:      opts.DefaultFont(),
		FontMetrics:      m,
		PaperSizes:       pdf.PaperSizes,
		PaperSize:        [4]float64{0, 0, 612, 792},
		Protocol:         "file://",
		Host:             "",
		Chroot:           []string{chrootDir},
		AllowedProtocols: allowed,
	}
	for _, j := range jobs {
		var warnings []string
		var root *style.Style
		cfg := shared.Silenced()
		cfg.Silent = false
		cfg.RootStyle = func() *style.Style { return root }
		cfg.BasePath = filepath.ToSlash(j.Base) + "/"
		cfg.Warnings = &warnings

		line(&b, "job", j.Name)
		if j.Type == "attr" {
			data, err := os.ReadFile(j.HTML)
			if err != nil {
				panic(err)
			}
			doc := html.Load(data, "")
			i := 0
			for _, idx := range elementOrder(doc) {
				node := &domNode{d: doc, idx: idx}
				style.TranslateAttributes(node)
				line(&b, "attr", fmt.Sprintf("%d", i), node.NodeName(), node.GetAttribute(style.StyleAttr))
				i++
			}
		} else {
			for _, d := range j.Decls {
				imp := "0"
				if d.Important {
					imp = "1"
				}
				line(&b, "decl", d.Prop, d.Value, imp)
			}

			var parent *style.Style
			if len(j.Parent) > 0 {
				parent = style.New(cfg, 1)
				applyDecls(parent, j.Parent)
				parent.Inherit(nil)
			}
			st := style.New(cfg, 1)
			switch j.RemRoot {
			case "self":
				root = st
			case "parent":
				root = parent
			}
			for _, block := range j.Merge {
				tmp := style.New(cfg, 1)
				applyDecls(tmp, block)
				st.Merge(tmp)
			}
			applyDecls(st, j.Decls)
			st.Inherit(parent)
			dumpStyle(&b, st)
		}
		for _, w := range warnings {
			line(&b, "warn", w)
		}
	}
	return b.String()
}

func applyDecls(st *style.Style, ds []decl) {
	for _, d := range ds {
		st.SetProp(d.Prop, d.Value, d.Important, d.Clear)
	}
}

// dumpStyle mirrors reference/styles.php's dumpStyle.
func dumpStyle(b *strings.Builder, st *style.Style) {
	for _, prop := range st.PropsSpecified() {
		line(b, "pspec", prop)
	}
	for _, prop := range st.ImportantProps() {
		line(b, "imp", prop)
	}

	order := append([]string{}, style.DefaultsOrder()...)
	for _, prop := range st.PropKeys() {
		if strings.HasPrefix(prop, "--") {
			order = append(order, prop)
		}
	}

	for _, prop := range order {
		spec, err := st.GetSpecified(prop)
		if err != nil {
			panic(err)
		}
		line(b, "spec", prop, dumpVal(spec))
		line(b, "comp", prop, dumpVal(st.Computed(prop)))
		used, err := st.Get(prop)
		if err != nil {
			line(b, "used", prop, "e"+esc(err.Error()))
		} else {
			line(b, "used", prop, dumpVal(used))
		}
	}
}

// esc escapes a dump field as reference/styles.php does.
func esc(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\t", "\\t")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return strings.ReplaceAll(s, "\r", "\\r")
}

func line(w *strings.Builder, fields ...string) {
	for i, f := range fields {
		if i > 0 {
			w.WriteByte('\t')
		}
		w.WriteString(esc(f))
	}
	w.WriteByte('\n')
}

// f10 formats a float like PHP's sprintf('%.10F').
func f10(v float64) string {
	if v == 0 {
		v = 0 // PHP prints an exact -0 without the sign
	}
	return fmt.Sprintf("%.10f", v)
}

// rawArray is an already key-tagged nested array body.
type rawArray [][2]any

// dumpVal renders a value in the typed encoding of reference/styles.php.
func dumpVal(v style.Value) string {
	switch x := v.(type) {
	case rawArray:
		return dumpArray(x)
	case nil:
		return "n"
	case bool:
		if x {
			return "b1"
		}
		return "b0"
	case int:
		return "i" + fmt.Sprintf("%d", x)
	case float64:
		return "f" + f10(x)
	case string:
		return "s" + esc(x)
	case style.ContentPart:
		return "p" + style.ContentPartName(x) + ":" + esc(style.ContentPartString(x))
	case *style.Color:
		if x.CMYK {
			return dumpArray([][2]any{
				{"#0", x.Comp[0]}, {"#1", x.Comp[1]}, {"#2", x.Comp[2]}, {"#3", x.Comp[3]},
				{"'c", x.Comp[0]}, {"'m", x.Comp[1]}, {"'y", x.Comp[2]}, {"'k", x.Comp[3]},
				{"'alpha", x.Alpha}, {"'hex", x.Hex},
			})
		}
		if x.Valid {
			return dumpArray([][2]any{
				{"#0", x.Comp[0]}, {"#1", x.Comp[1]}, {"#2", x.Comp[2]}, {"#3", nil},
				{"'alpha", x.Alpha}, {"'hex", x.Hex},
				{"'r", x.Comp[0]}, {"'g", x.Comp[1]}, {"'b", x.Comp[2]},
			})
		}
		return dumpArray([][2]any{
			{"#0", nil}, {"#1", nil}, {"#2", nil}, {"#3", nil},
			{"'alpha", x.Alpha}, {"'hex", x.Hex},
		})
	case []string:
		entries := make([][2]any, len(x))
		for i, s := range x {
			entries[i] = [2]any{fmt.Sprintf("#%d", i), s}
		}
		return dumpArray(entries)
	case []style.Value:
		entries := make([][2]any, len(x))
		for i, item := range x {
			entries[i] = [2]any{fmt.Sprintf("#%d", i), item}
		}
		return dumpArray(entries)
	case [2]style.Value:
		return dumpArray([][2]any{{"#0", x[0]}, {"#1", x[1]}})
	case [2]float64:
		return dumpArray([][2]any{{"#0", x[0]}, {"#1", x[1]}})
	case [3]style.Value:
		return dumpArray([][2]any{{"#0", x[0]}, {"#1", x[1]}, {"#2", x[2]}})
	case []style.Transform:
		entries := make([][2]any, len(x))
		for i, t := range x {
			args := make([][2]any, len(t.Args))
			for j, a := range t.Args {
				args[j] = [2]any{fmt.Sprintf("#%d", j), a}
			}
			entries[i] = [2]any{fmt.Sprintf("#%d", i), rawArray{{"#0", t.Name}, {"#1", rawArray(args)}}}
		}
		return dumpArray(entries)
	case [][2]string:
		entries := make([][2]any, len(x))
		for i, p := range x {
			entries[i] = [2]any{fmt.Sprintf("#%d", i), rawArray{{"#0", p[0]}, {"#1", p[1]}}}
		}
		return dumpArray(entries)
	case []style.CounterDef:
		entries := make([][2]any, len(x))
		for i, c := range x {
			entries[i] = [2]any{"'" + esc(c.Name), c.Value}
		}
		return dumpArray(entries)
	case []style.ContentPart:
		entries := make([][2]any, len(x))
		for i, p := range x {
			entries[i] = [2]any{fmt.Sprintf("#%d", i), p}
		}
		return dumpArray(entries)
	default:
		return "?"
	}
}

func dumpArray(entries [][2]any) string {
	parts := make([]string, len(entries))
	for i, e := range entries {
		parts[i] = e[0].(string) + "=" + dumpVal(e[1])
	}
	return fmt.Sprintf("a%d[%s]", len(entries), strings.Join(parts, ","))
}

// elementOrder lists the element nodes of a document in document order.
func elementOrder(doc *html.Document) []int32 {
	var out []int32
	var walk func(n int32)
	walk = func(n int32) {
		node := &doc.Nodes[n]
		if node.Type == html.ElementNode {
			out = append(out, n)
		}
		for c := node.FirstChild; c >= 0; c = doc.Nodes[c].NextSibling {
			walk(c)
		}
	}
	walk(0)
	return out
}

// domNode adapts an html.Document node to style.AttrNode.
type domNode struct {
	d   *html.Document
	idx int32
}

func (n *domNode) NodeName() string { return n.d.Nodes[n.idx].Name }

func (n *domNode) GetAttribute(name string) string {
	for _, a := range n.d.Nodes[n.idx].Attrs {
		if a.Name == name {
			return a.Value
		}
	}
	return ""
}

func (n *domNode) HasAttribute(name string) bool {
	for _, a := range n.d.Nodes[n.idx].Attrs {
		if a.Name == name {
			return true
		}
	}
	return false
}

func (n *domNode) SetAttribute(name, value string) {
	attrs := &n.d.Nodes[n.idx].Attrs
	for i := range *attrs {
		if (*attrs)[i].Name == name {
			(*attrs)[i].Value = value
			return
		}
	}
	*attrs = append(*attrs, html.Attr{Name: name, Value: value})
}

func (n *domNode) Attributes() []style.AttrEntry {
	src := n.d.Nodes[n.idx].Attrs
	out := make([]style.AttrEntry, len(src))
	for i, a := range src {
		out[i] = style.AttrEntry{Name: a.Name, Value: a.Value}
	}
	return out
}

func (n *domNode) ChildElements() []style.AttrNode {
	var out []style.AttrNode
	for c := n.d.Nodes[n.idx].FirstChild; c >= 0; c = n.d.Nodes[c].NextSibling {
		if n.d.Nodes[c].Type == html.ElementNode {
			out = append(out, &domNode{d: n.d, idx: c})
		}
	}
	return out
}

func (n *domNode) ElementsByTagName(tag string) []style.AttrNode {
	var out []style.AttrNode
	var walk func(i int32)
	walk = func(i int32) {
		for c := n.d.Nodes[i].FirstChild; c >= 0; c = n.d.Nodes[c].NextSibling {
			node := &n.d.Nodes[c]
			if node.Type == html.ElementNode && node.Name == tag {
				out = append(out, &domNode{d: n.d, idx: c})
			}
			walk(c)
		}
	}
	walk(n.idx)
	return out
}

// --- case collection ---------------------------------------------------------

func collectJobs(root string) []job {
	var jobs []job
	singles := map[string]bool{}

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
		doc := html.Load(data, "")
		base := filepath.Dir(path)

		sheets := []struct {
			base string
			text string
		}{}
		inline := []string{}
		for _, idx := range elementOrder(doc) {
			node := &domNode{d: doc, idx: idx}
			switch node.NodeName() {
			case "style":
				sheets = append(sheets, struct {
					base string
					text string
				}{base, node.textContent()})
			case "link":
				href := node.GetAttribute("href")
				if href == "" || strings.Contains(href, "://") || strings.HasPrefix(href, "data:") {
					continue
				}
				href = strings.SplitN(strings.SplitN(href, "#", 2)[0], "?", 2)[0]
				linkPath := filepath.Join(base, filepath.FromSlash(href))
				linkData, err := os.ReadFile(linkPath)
				if err != nil {
					continue
				}
				sheets = append(sheets, struct {
					base string
					text string
				}{filepath.Dir(linkPath), string(linkData)})
			}
			if st := node.GetAttribute("style"); st != "" {
				inline = append(inline, st)
			}
		}

		blockIndex := 0
		addBlocks := func(base string, blocks [][]decl) {
			for _, ds := range blocks {
				ds = withinPCREBudget(ds)
				if len(ds) == 0 {
					continue
				}
				for _, d := range ds {
					key := d.Prop + "\x00" + d.Value + "\x00" + fmt.Sprintf("%v%v", d.Important, d.Clear)
					if !singles[key] {
						singles[key] = true
						jobs = append(jobs, job{
							Name:  fmt.Sprintf("%s#decl:%s", rel, d.Prop),
							Type:  "style",
							Base:  base,
							Decls: []decl{d},
						})
					}
				}
				jobs = append(jobs, job{
					Name:  fmt.Sprintf("%s#block%d", rel, blockIndex),
					Type:  "style",
					Base:  base,
					Decls: ds,
				})
				blockIndex++
			}
		}
		for _, sheet := range sheets {
			addBlocks(sheet.base, parseCSSDecls(sheet.text))
		}
		for _, st := range inline {
			addBlocks(base, [][]decl{parseDecls(st)})
		}

		jobs = append(jobs, job{Name: "attr:" + rel, Type: "attr", HTML: path})
	}

	// standalone stylesheets of the feature fixtures
	cssDir := filepath.Join(root, "fixtures", "features", "css")
	entries, _ := os.ReadDir(cssDir)
	names := []string{}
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
		for i, ds := range parseCSSDecls(string(data)) {
			if len(ds) == 0 {
				continue
			}
			jobs = append(jobs, job{
				Name:  fmt.Sprintf("features/css/%s#block%d", name, i),
				Type:  "style",
				Base:  cssDir,
				Decls: ds,
			})
		}
	}

	return jobs
}

func (n *domNode) textContent() string {
	var b strings.Builder
	var walk func(i int32)
	walk = func(i int32) {
		for c := n.d.Nodes[i].FirstChild; c >= 0; c = n.d.Nodes[c].NextSibling {
			node := &n.d.Nodes[c]
			if node.Type == html.TextNode || node.Type == html.CDataNode {
				b.WriteString(node.Data)
			}
			walk(c)
		}
	}
	walk(n.idx)
	return b.String()
}

// parseCSSDecls returns the declarations of every rule body of a stylesheet,
// one block per body (nested at-rule bodies included). Bodies with nested
// blocks are at-rule containers: their flat text is a prelude, not
// declarations.
func parseCSSDecls(text string) [][]decl {
	var out [][]decl
	_, groups := splitGroups(text)
	for _, g := range groups {
		out = append(out, declsOfGroup(g)...)
	}
	return out
}

func declsOfGroup(g string) [][]decl {
	flat, nested := splitGroups(g)
	var out [][]decl
	if len(nested) == 0 {
		if ds := parseDecls(flat); len(ds) > 0 {
			out = append(out, ds)
		}
		return out
	}
	for _, n := range nested {
		out = append(out, declsOfGroup(n)...)
	}
	return out
}

// splitGroups separates the text outside balanced brace groups from the group
// contents, skipping strings and comments.
func splitGroups(s string) (flat string, groups []string) {
	var b strings.Builder
	for i := 0; i < len(s); {
		switch {
		case strings.HasPrefix(s[i:], "/*"):
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return b.String(), groups
			}
			i += end + 4
		case s[i] == '"' || s[i] == '\'':
			q := s[i]
			j := i + 1
			for j < len(s) && s[j] != q {
				if s[j] == '\\' {
					j++
				}
				j++
			}
			b.WriteString(s[i : j+1])
			i = j + 1
		case s[i] == '{':
			depth := 0
			j := i
			for ; j < len(s); j++ {
				if s[j] == '"' || s[j] == '\'' {
					q := s[j]
					j++
					for j < len(s) && s[j] != q {
						if s[j] == '\\' {
							j++
						}
						j++
					}
					continue
				}
				if s[j] == '{' {
					depth++
				} else if s[j] == '}' {
					depth--
					if depth == 0 {
						break
					}
				}
			}
			if j >= len(s) {
				return b.String(), groups
			}
			groups = append(groups, s[i+1:j])
			i = j + 1
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	return b.String(), groups
}

// parseDecls splits a declaration block as Stylesheet::_parse_properties does.
func parseDecls(block string) []decl {
	var out []decl
	for _, p := range splitDeclList(block) {
		p = trimPHP(p)
		if p == "" {
			continue
		}
		important := false
		if strings.HasSuffix(p, "important") {
			tmp := strings.TrimRight(p[:len(p)-9], " \t\n\r\x00\x0B")
			if strings.HasSuffix(tmp, "!") {
				p = strings.TrimRight(tmp[:len(tmp)-1], " \t\n\r\x00\x0B")
				important = true
			}
		}
		i := strings.IndexByte(p, ':')
		if i < 0 {
			continue
		}
		name := strings.TrimRight(p[:i], " \t\n\r\x00\x0B")
		value := strings.TrimLeft(p[i+1:], " \t\n\r\x00\x0B")
		// Regular (non-custom) properties are case-insensitive
		if !strings.HasPrefix(name, "--") {
			name = strings.ToLower(name)
		}
		out = append(out, decl{Prop: name, Value: value, Important: important})
	}
	return out
}

// splitDeclList splits a property string on unescaped semicolons outside
// strings and parentheses, as _parse_properties does.
func splitDeclList(s string) []string {
	delims := map[byte]byte{'"': '"', '\'': '\'', '(': ')'}
	var out []string
	var delim byte
	start := 0
	for pos := 0; pos < len(s); pos++ {
		char := s[pos]
		var p byte
		if pos > 0 {
			p = s[pos-1]
		}
		if delim != 0 {
			if char == delims[delim] && p != '\\' {
				delim = 0
			}
			continue
		}
		if d, ok := delims[char]; ok && p != '\\' {
			delim = d
			continue
		}
		if char == ';' && p != '\\' {
			out = append(out, s[start:pos])
			start = pos + 1
		}
	}
	out = append(out, s[start:])
	return out
}

func trimPHP(s string) string {
	return strings.Trim(s, " \t\n\r\x00\x0B")
}

// phpURLBudget is the longest url() content Stylesheet::resolve_url matches
// under PHP's default pcre.backtrack_limit (1,000,000); longer values resolve
// to none in PHP but load in Go (PLAN.md, Known deviations).
const phpURLBudget = 499998

var (
	urlContent  = regexp.MustCompile(`(?i)url\(\s*([^)]*)\)`)
	pcreSkipped int
)

// withinPCREBudget drops declarations with a url() past phpURLBudget.
func withinPCREBudget(ds []decl) []decl {
	out := ds[:0:0]
	for _, d := range ds {
		over := false
		for _, m := range urlContent.FindAllStringSubmatch(d.Value, -1) {
			if len(m[1]) > phpURLBudget {
				over = true
			}
		}
		if over {
			pcreSkipped++
			continue
		}
		out = append(out, d)
	}
	return out
}
