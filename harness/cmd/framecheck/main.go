// Command framecheck compares the constructed frame tree of every fixture
// between dompdf and Go: reference/frames.php against the Go pipeline
// (html.Load, frame.PrepareDOM, the stylesheet wiring of computedcheck,
// css.ApplyStyles, frame construction and the Factory decoration), the M8 done
// condition.
//
//	go run ./harness/cmd/framecheck [-filter]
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
	rootDir  string
	repoRoot string
	chroot   string
	fontDir  string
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
	args := append(append([]string{}, fixtures.PHPArgs...), filepath.Join(repoRoot, "reference", "frames.php"), fixture)
	cmd := exec.Command("php", args...)
	out, err := cmd.Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "php frames.php %s failed: %v\n", fixture, err)
		os.Exit(1)
	}
	return string(out)
}

// goDump runs the Go pipeline and dumps the same tree as reference/frames.php.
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

	// Frame construction and the Factory decoration (render()'s frame work)
	tree, err := frame.Build(doc)
	if err != nil {
		panic(err)
	}
	tree.StyleCfg = scfg
	tree.Metrics = fm
	tree.AssignStyles(styles)
	tree.DecorateAll()
	return frame.Dump(tree)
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
