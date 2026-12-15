// Command computedcheck compares the computed and used style values of every element of the
// fixtures between dompdf's cascade and the Go one: reference/computed.php against
// css.ApplyStyles over html.Load, the M7 done condition.
//
//	go run ./harness/cmd/computedcheck [-filter]
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/onpaysb/dompdf-go/css"
	"github.com/onpaysb/dompdf-go/dompdf"
	"github.com/onpaysb/dompdf-go/font"
	"github.com/onpaysb/dompdf-go/frame"
	"github.com/onpaysb/dompdf-go/harness/fixtures"
	"github.com/onpaysb/dompdf-go/html"
	"github.com/onpaysb/dompdf-go/pdf"
	"github.com/onpaysb/dompdf-go/style"
)

var (
	rootDir     string
	repoRoot    string
	chroot      string
	fontDir     string
	sortedProps []string
)

func main() {
	root := fixtures.Root()
	repoRoot = root
	rootDir, _ = filepath.Abs(filepath.Join(root, "reference", "vendor", "dompdf", "dompdf"))
	chroot, _ = filepath.Abs(filepath.Join(root, "fixtures"))
	fontDir = filepath.Join(repoRoot, "reference", "fonts")
	os.MkdirAll(fontDir, 0o755)
	// PHP's realpath gives the on-disk case; match it for path comparisons
	rootDir, _ = filepath.EvalSymlinks(rootDir)
	chroot, _ = filepath.EvalSymlinks(chroot)
	fontDir, _ = filepath.EvalSymlinks(fontDir)
	sortedProps = style.DefaultsOrder()
	sortStrings(sortedProps)

	filter := ""
	if len(os.Args) > 2 && os.Args[1] == "-filter" {
		filter = os.Args[2]
	} else if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		filter = os.Args[1]
	}
	files, err := fixtures.Find(root, filter)
	if err != nil {
		panic(err)
	}

	ok, failed := 0, 0
	for _, file := range files {
		path := filepath.Join(root, filepath.FromSlash(file))
		// both sides start from the same font registration state
		os.Remove(filepath.Join(fontDir, "installed-fonts.json"))
		want := runPHP(path)
		os.Remove(filepath.Join(fontDir, "installed-fonts.json"))
		got := goDump(path)
		if want == got {
			ok++
			continue
		}
		failed++
		if failed <= 20 {
			fmt.Printf("=== %s\n", file)
			wl, gl := strings.Split(want, "\n"), strings.Split(got, "\n")
			diffs := 0
			for i := 0; i < len(wl) || i < len(gl); i++ {
				var a, b string
				if i < len(wl) {
					a = wl[i]
				}
				if i < len(gl) {
					b = gl[i]
				}
				if a != b {
					fmt.Printf("  line %d:\n    PHP: %.160q\n    Go:  %.160q\n", i+1, a, b)
					diffs++
					if diffs >= 5 {
						break
					}
				}
			}
		}
	}
	fmt.Printf("\n%d OK, %d failed\n", ok, failed)
	if failed > 0 {
		os.Exit(1)
	}
}

func runPHP(fixture string) string {
	args := append(append([]string{}, fixtures.PHPArgs...), filepath.Join(repoRoot, "reference", "computed.php"), fixture)
	cmd := exec.Command("php", args...)
	out, err := cmd.Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "php computed.php %s failed: %v\n", fixture, err)
		os.Exit(1)
	}
	return string(out)
}

// goDump runs the Go pipeline and dumps the same values as reference/computed.php.
func goDump(fixture string) string {
	src, err := os.ReadFile(fixture)
	if err != nil {
		panic(err)
	}
	doc := html.Load(src, "")
	frame.PrepareDOM(doc)

	// Options and font metrics, as the document's
	opts := dompdf.NewOptions(rootDir)
	opts.SetFontDir(fontDir)
	opts.SetFontCache(fontDir)
	opts.SetChroot([]string{chroot})
	canvas := pdf.NewCanvas([4]float64{0, 0, 612, 792}, pdf.CanvasOptions{
		FontCache:       fontDir,
		TempDir:         os.TempDir(),
		FontSubsetting:  true,
		FontHeightRatio: 1.1,
	})
	fm := font.NewMetrics(canvas, opts)

	// The stylesheet context of the document (processHtml)
	protocol, host, basePath := "", "", ""
	if base := doc.BaseHref(); base != "" {
		protocol, host, basePath, _ = css.ExplodeURL(base)
	}
	cfg := css.Config{
		Protocol:         protocol,
		Host:             host,
		BasePath:         basePath,
		Chroot:           []string{chroot},
		RootDir:          rootDir,
		DefaultMediaType: "screen",
		DPI:              96,
		PaperWidth:       612,
		PaperHeight:      792,
		AllowedProtocols: allowedProtocols(opts),
	}

	scfg := &style.Config{
		DPI:         96,
		DefaultFont: "serif",
		FontMetrics: fm,
		PaperSizes:  pdf.PaperSizes,
		PaperSize:   [4]float64{0, 0, 612, 792},
		Protocol:    protocol,
		Host:        host,
		BasePath:    basePath,
		Chroot:      []string{chroot},
	}

	cfg.RegisterFont = func(ff css.FontFace, src css.FontSource) bool {
		// _parse_font_face's $style: the raw family and the computed weight and style
		st := style.New(scfg, int(css.OrigAuthor))
		familyRaw := ""
		for _, d := range ff.Descriptors {
			st.SetProp(d.Property, d.Value, d.Important, false)
			if strings.HasPrefix(d.Property, "font-family") || d.Property == "font_family" {
				familyRaw = strings.Trim(d.Value, " \t\n\r\x0B\"'")
			}
		}
		weight, _ := st.Get("font_weight")
		fstyle, _ := st.Get("font_style")
		return fm.RegisterFont(font.FontStyle{
			Family: familyRaw,
			Weight: fmt.Sprint(weight),
			Style:  fmt.Sprint(fstyle),
		}, src.Path)
	}
	sheet := css.New(cfg)

	// UA stylesheet first, then the document's stylesheets in order (processHtml)
	sheet.LoadCSSFile(rootDir+"/lib/res/html.css", css.OrigUA)
	accepted := append(append([]string{}, css.AcceptedGenericMediaType...), "screen")
	for _, ss := range doc.Stylesheets() {
		if ss.Link {
			if !linkAccepted(ss, accepted) {
				continue
			}
			if url := css.BuildURL(protocol, host, basePath, ss.Href, []string{chroot}); url != nil {
				sheet.LoadCSSFile(*url, css.OrigAuthor)
			}
		} else {
			if ss.Media != "" && !containsString(accepted, ss.Media) {
				continue
			}
			sheet.LoadCSS(ss.Content, css.OrigAuthor)
		}
	}

	scfg.Blobs = blobsOf(sheet)

	var styles map[int32]*style.Style
	scfg.RootStyle = func() *style.Style {
		order := css.ElementOrder(doc)
		if len(order) == 0 {
			return nil
		}
		return styles[order[0]]
	}

	styles = sheet.ApplyStyles(doc, scfg, 612, 792)

	var b strings.Builder
	for i, node := range dumpElements(doc) {
		st := styles[node]
		fmt.Fprintf(&b, "elem %d %s\n", i, esc(doc.Nodes[node].Name))
		for _, prop := range sortedProps {
			v, err := st.Get(prop)
			if err != nil {
				v = nil
			}
			fmt.Fprintf(&b, "value %d %s %s\n", i, esc(prop), val(v))
		}
	}
	return b.String()
}

// dumpElements numbers the frames the way reference/computed.php does: the frame elements in
// document order, without the dompdf_generated ones (img_generated counts).
func dumpElements(doc *html.Document) []int32 {
	var out []int32
	for _, node := range frame.FrameElements(doc) {
		if doc.Nodes[node].Name == "dompdf_generated" {
			continue
		}
		out = append(out, node)
	}
	return out
}

func blobsOf(sheet *css.Stylesheet) map[string]string {
	blobs, _ := sheet.Blobs()
	return blobs
}

// allowedProtocols converts the options' protocol rules for the stylesheet loader.
func allowedProtocols(opts *dompdf.Options) map[string][]css.ProtocolRule {
	out := map[string][]css.ProtocolRule{}
	for proto, rules := range opts.AllowedProtocols() {
		for _, r := range rules {
			r := r
			out[proto] = append(out[proto], css.ProtocolRule(r))
		}
	}
	return out
}

// linkAccepted is processHtml's <link rel=stylesheet> acceptance.
func linkAccepted(ss html.Stylesheet, accepted []string) bool {
	rel := strings.ToLower(ss.Rel)
	typ := strings.ToLower(ss.Type)
	if !strings.Contains(rel, "stylesheet") && typ != "text/css" {
		return false
	}
	if strings.Contains(rel, "alternate") {
		return false
	}
	mediaList := strings.FieldsFunc(ss.Media, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || r == ',' || r == '\r' || r == '\f'
	})
	if len(mediaList) > 0 {
		for _, m := range mediaList {
			if containsString(accepted, strings.ToLower(strings.TrimSpace(m))) {
				return true
			}
		}
		return false
	}
	return true
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func num(v float64) string { return fmt.Sprintf("n %.10F", v) }

// val encodes a value as reference/computed.php's val().
func val(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		if x {
			return "b 1"
		}
		return "b 0"
	case int:
		return num(float64(x))
	case float64:
		return num(x)
	case string:
		return "s " + esc(x)
	case *style.Color:
		if x == nil {
			return "null"
		}
		if !x.Valid && x.Hex == nil && x.Comp[0] == nil {
			return "a[0=null,1=null,2=null,3=null,alpha=" + num(x.Alpha) + ",hex=null]"
		}
		var b strings.Builder
		b.WriteString("a[0=" + val(x.Comp[0]) + ",1=" + val(x.Comp[1]) + ",2=" + val(x.Comp[2]) + ",3=" + val(x.Comp[3]))
		if x.CMYK {
			b.WriteString(",c=" + val(x.Comp[0]) + ",m=" + val(x.Comp[1]) + ",y=" + val(x.Comp[2]) + ",k=" + val(x.Comp[3]))
		}
		b.WriteString(",alpha=" + num(x.Alpha) + ",hex=" + val(x.Hex))
		if !x.CMYK {
			b.WriteString(",r=" + val(x.Comp[0]) + ",g=" + val(x.Comp[1]) + ",b=" + val(x.Comp[2]))
		}
		b.WriteString("]")
		return b.String()
	case []string:
		return arr(len(x), func(i int) any { return x[i] })
	case []any:
		return arr(len(x), func(i int) any { return x[i] })
	case [2]any:
		return arr(2, func(i int) any { return x[i] })
	case [3]any:
		return arr(3, func(i int) any { return x[i] })
	case [2]float64:
		return arr(2, func(i int) any { return x[i] })
	case [2]string:
		return arr(2, func(i int) any { return x[i] })
	case [][2]string:
		return arr(len(x), func(i int) any { return x[i] })
	case []style.CounterDef:
		var parts []string
		for _, d := range x {
			parts = append(parts, esc(d.Name)+"="+num(float64(d.Value)))
		}
		return "a[" + strings.Join(parts, ",") + "]"
	case []style.Transform:
		return arr(len(x), func(i int) any { return [2]any{x[i].Name, x[i].Args} })
	case []style.ContentPart:
		return arr(len(x), func(i int) any { return x[i] })
	case []float64:
		return arr(len(x), func(i int) any { return x[i] })
	case style.StringPart:
		return "o StringPart string=" + val(x.String)
	case style.Attr:
		return "o Attr attribute=" + val(x.Attribute)
	case style.Counter:
		return "o Counter name=" + val(x.Name) + ",style=" + val(x.Style)
	case style.Counters:
		return "o Counters name=" + val(x.Name) + ",style=" + val(x.Style) + ",string=" + val(x.String)
	case style.Url:
		return "o Url url=" + val(x.URL)
	case style.OpenQuote:
		return "o OpenQuote "
	case style.CloseQuote:
		return "o CloseQuote "
	case style.NoOpenQuote:
		return "o NoOpenQuote "
	case style.NoCloseQuote:
		return "o NoCloseQuote "
	}
	return "?"
}

func arr(n int, at func(i int) any) string {
	parts := make([]string, n)
	for i := 0; i < n; i++ {
		parts[i] = fmt.Sprintf("%d=%s", i, val(at(i)))
	}
	return "a[" + strings.Join(parts, ",") + "]"
}

func esc(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\t", "\\t")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return strings.ReplaceAll(s, "\r", "\\r")
}
