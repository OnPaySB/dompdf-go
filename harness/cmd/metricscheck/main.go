// Command metricscheck compares the Go font registry and text metrics (font package) with
// dompdf's FontMetrics: it dumps both through reference/metrics.php and its own Go run and
// diffs the lines. It covers the M4 done condition (text width and height for the core fonts,
// Arimo and DejaVu Sans) and the registry, @font-face registration and mapTextToFonts tasks.
//
//	go run ./harness/cmd/metricscheck
package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/onpaysb/dompdf-go/dompdf"
	"github.com/onpaysb/dompdf-go/font"
	"github.com/onpaysb/dompdf-go/harness/fixtures"
	"github.com/onpaysb/dompdf-go/pdf"
)

func main() {
	root := fixtures.Root()
	rootDir := filepath.Join(root, "reference", "vendor", "dompdf", "dompdf")
	chrootDir := filepath.Join(root, "fixtures")
	fontsDir := filepath.Join(root, "fixtures", "features", "fonts")
	tmp, err := os.MkdirTemp("", "dompdf-metrics")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)

	ok, failed := 0, 0
	for _, ratio := range []float64{1.1, 1.3} {
		want := runPHP(root, rootDir, tmp, chrootDir, fontsDir, ratio)
		got := runGo(rootDir, tmp, chrootDir, fontsDir, ratio)

		wl, gl := strings.Split(want, "\n"), strings.Split(got, "\n")
		runOK, runFailed, diffs := 0, 0, 0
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
					runOK++
				}
				continue
			}
			runFailed++
			if diffs < 10 {
				fmt.Printf("ratio %.1f line %d:\n    PHP: %.200q\n    Go:  %.200q\n", ratio, i+1, a, b)
				diffs++
			}
		}
		fmt.Printf("ratio %.1f: %d lines equal, %d differ\n\n", ratio, runOK, runFailed)
		ok += runOK
		failed += runFailed
	}
	fmt.Printf("%d OK, %d failed\n", ok, failed)
	if failed > 0 {
		os.Exit(1)
	}
}

// wipe empties the shared font directory so both sides start from the same state.
func wipe(dir string) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		os.RemoveAll(filepath.Join(dir, e.Name()))
	}
}

func runPHP(root, rootDir, fontDir, chrootDir, fontsDir string, ratio float64) string {
	wipe(fontDir)
	args := append(append([]string{}, fixtures.PHPArgs...), filepath.Join(root, "reference", "metrics.php"),
		rootDir, fontDir, chrootDir, fontsDir, fmt.Sprintf("--ratio=%g", ratio))
	cmd := exec.Command("php", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "php metrics.php failed: %v\n%s\n", err, stderr.String())
		os.Exit(1)
	}
	return string(out)
}

func runGo(rootDir, fontDir, chrootDir, fontsDir string, ratio float64) string {
	wipe(fontDir)
	var b strings.Builder
	goDump(&b, rootDir, fontDir, chrootDir, fontsDir, ratio)
	return b.String()
}

// esc escapes a dump field as reference/metrics.php does.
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

func num(v float64) string { return fmt.Sprintf("%.10f", v) }

// goDump mirrors reference/metrics.php line for line on the Go side.
func goDump(w *strings.Builder, rootDir, fontDir, chrootDir, fontsDir string, ratio float64) {
	opts := dompdf.NewOptions(rootDir)
	opts.SetFontDir(fontDir)
	opts.SetFontCache(fontDir)
	opts.SetChroot([]string{chrootDir})
	opts.SetFontHeightRatio(ratio)
	canvas := pdf.NewCanvas([4]float64{0, 0, 612, 792}, pdf.CanvasOptions{
		FontCache:       fontDir,
		TempDir:         os.TempDir(),
		FontSubsetting:  true,
		FontHeightRatio: ratio,
	})
	m := font.NewMetrics(canvas, opts)

	// getType
	for _, t := range []string{
		"normal normal", "bold normal", "bold italic", "italic", "oblique", "700", "100",
		"900 italic", "200 oblique", "bold", "1200", "500", "BOLD", "Italic", "", "normal bold",
		"300 oblique", "500 Oblique", "1000", "400 italic", "400", "600 italic",
	} {
		line(w, "type", t, m.Type(t))
	}

	// getFamily
	for _, f := range []string{"helvetica", "'Serif'", "DejaVu Sans", "MONOSPACE", "missing", "arimo", "']'"} {
		v := m.Family(f)
		s := "null"
		if v != nil {
			s = strings.Join(v.Keys(), ",")
		}
		line(w, "family", f, s)
	}

	// getFont, direct lookups (before registration)
	families := []string{
		"serif", "sans-serif", "monospace", "fixed", "courier", "helvetica", "times", "times-roman",
		"zapfdingbats", "symbol", "dejavu sans", "dejavu sans mono", "dejavu serif",
		"'Serif'", `"helvetica"`, "HELVETICA", "Arimo", "missing",
	}
	subtypes := []string{
		"normal", "bold", "italic", "bold_italic", "100", "200", "300", "500", "600", "800", "900",
		"700_italic", "BOLD", "Italic", "bold italic", "", "0", "weird", "normal ",
	}
	for _, fam := range families {
		for _, subtype := range subtypes {
			line(w, "font", "serif", fam, subtype, fontResult(m.Font(&fam, subtype)))
		}
	}

	// getFont, fallback lookups (nil family, empty and "0" families), with the default font switched
	for _, defaultFont := range []string{"serif", "helvetica", "dejavu sans", "missing-font"} {
		opts.SetDefaultFont(defaultFont)
		for _, subtype := range []string{"normal", "bold", "italic", "bold_italic", "100", "bold_italic", "300_italic"} {
			line(w, "font", defaultFont, "NULL", subtype, fontResult(m.Font(nil, subtype)))
		}
		for _, fam := range []string{"", "0"} {
			label := `""`
			if fam != "" {
				label = fam
			}
			for _, subtype := range []string{"normal", "bold"} {
				line(w, "font", defaultFont, label, subtype, fontResult(m.Font(&fam, subtype)))
			}
		}
	}
	opts.SetDefaultFont("serif")

	// registerFont (@font-face loading)
	arimoData, err := os.ReadFile(filepath.Join(fontsDir, "Arimo-Regular.ttf"))
	if err != nil {
		panic(err)
	}
	regCases := []struct{ family, weight, style, uri string }{
		{"Arimo", "normal", "normal", fontsDir + "/Arimo-Regular.ttf"},
		{"Arimo", "700", "normal", fontsDir + "/Arimo-Bold.ttf"},
		{"Arimo", "normal", "italic", "data:font/ttf;base64," + base64.StdEncoding.EncodeToString(arimoData)},
		{"Arimo", "normal", "oblique", "https://example.com/font.ttf"},
		{"Arimo", "bold", "italic", rootDir + "/lib/fonts/mustRead.html"},
		{"Arimo2", "normal", "normal", rootDir + "/lib/fonts/DejaVuSans.ttf"},
	}
	for _, c := range regCases {
		ok := m.RegisterFont(font.FontStyle{Family: c.family, Weight: c.weight, Style: c.style}, c.uri)
		result := "fail"
		if ok {
			result = "ok"
		}
		line(w, "reg", c.family, c.weight, c.style, result)
	}

	// getFont and getFamily after registration
	for _, fam := range []string{"arimo", "Arimo", "arimo2", "arimo3"} {
		for _, subtype := range []string{"normal", "bold", "italic", "bold_italic"} {
			line(w, "font", "serif", fam, subtype, fontResult(m.Font(&fam, subtype)))
		}
		v := m.Family(fam)
		s := "null"
		if v != nil {
			s = strings.Join(v.Keys(), ",")
		}
		line(w, "family", fam, s)
	}

	// Text widths, font heights and baselines for every core font, Arimo and DejaVu Sans
	metricFonts := []string{}
	for _, fs := range []struct{ family, subtype string }{
		{"courier", "normal"}, {"courier", "bold"}, {"courier", "italic"}, {"courier", "bold_italic"},
		{"helvetica", "normal"}, {"helvetica", "bold"}, {"helvetica", "italic"}, {"helvetica", "bold_italic"},
		{"times", "normal"}, {"times", "bold"}, {"times", "italic"}, {"times", "bold_italic"},
		{"times-roman", "normal"}, {"zapfdingbats", "normal"}, {"zapfdingbats", "bold"}, {"symbol", "normal"},
		{"serif", "normal"}, {"sans-serif", "normal"}, {"monospace", "normal"}, {"fixed", "italic"},
		{"dejavu sans", "normal"}, {"dejavu sans", "bold"}, {"dejavu sans", "italic"}, {"dejavu sans", "bold_italic"},
		{"dejavu serif", "normal"}, {"dejavu serif", "bold"}, {"dejavu sans mono", "normal"}, {"dejavu sans mono", "bold"},
		{"arimo", "normal"}, {"arimo", "bold"}, {"arimo", "italic"}, {"ARIMO", "normal"}, {"arimo2", "normal"},
	} {
		f := fs
		if fnt := m.Font(&f.family, f.subtype); fnt != nil {
			metricFonts = append(metricFonts, *fnt)
		}
	}

	sizes := []float64{6, 8, 9.5, 10, 11, 12, 13.5, 16, 24, 36, 72}
	texts := []string{
		"Hello, world",
		"Arimo regular text, 0123456789.",
		"Ąćęłńóśźż ÀÉÎÕÜ Ωμέγα Привет עברית العربية ✓ ✗ ★ → ∑ ∞ ﬁ ﬂ Ǆ ǅ",
		"Mono 0123456789 {}[] äöü ÅÆØ €£¥ “quotes” — … • ½ ¼ ‰",
		" ",
		"   ",
		"a",
		"",
		"The quick brown fox jumps over the lazy dog, again and again and again",
		"a\tb\nc",
	}
	spacings := [][2]float64{{0, 0}, {1.5, 0}, {0, -0.25}, {2, 0.5}}

	for _, fnt := range metricFonts {
		for _, size := range sizes {
			for _, text := range texts {
				for _, sp := range spacings {
					line(w, "w", fnt, num(size), num(sp[0]), num(sp[1]), text,
						num(m.TextWidth(text, fnt, size, sp[0], sp[1])))
				}
			}
			line(w, "h", fnt, num(size), num(m.FontHeight(fnt, size)))
			line(w, "b", fnt, num(size), num(m.FontBaseline(fnt, size)))
		}
	}

	// mapTextToFonts
	type mapCase struct {
		text            string
		families        []string
		subtype         string
		count           int
		returnSubstring bool
	}
	mapCases := []mapCase{
		{"AB", []string{"dejavu sans", "serif"}, "normal", -1, true},
		{"AΩB", []string{"helvetica", "dejavu sans"}, "normal", -1, true},
		{"AΩ字✓B", []string{"helvetica", "dejavu sans", "serif"}, "normal", 1, true},
		{"a\tb\nc", []string{"dejavu sans"}, "normal", -1, true},
		{"ΩΩ", []string{"helvetica"}, "normal", -1, true},
		{"", []string{"helvetica"}, "normal", -1, true},
		{"ABC", []string{"missing", "serif"}, "bold", -1, true},
		{"AΩB", []string{"helvetica", "dejavu sans"}, "normal", -1, false},
		{"Hello Ω", []string{"serif"}, "normal", 2, true},
	}
	for i, c := range mapCases {
		line(w, "mapcase", fmt.Sprintf("%d", i), c.text, strings.Join(c.families, ","), c.subtype,
			fmt.Sprintf("%d", c.count), bool01(c.returnSubstring))
		for _, run := range m.MapTextToFonts(c.text, c.families, c.subtype, c.count, c.returnSubstring) {
			line(w, "map", fmt.Sprintf("%d", i), fmt.Sprintf("%d", run.Start), fontResult(run.Font),
				fmt.Sprintf("%d", run.Length), run.Text)
		}
	}

	// warnings
	for _, warning := range m.Warnings {
		line(w, "warn", warning)
	}

	// the installed-fonts.json the registrations wrote
	data, _ := os.ReadFile(filepath.Join(fontDir, "installed-fonts.json"))
	line(w, "json", string(data))
}

func fontResult(f *string) string {
	if f == nil {
		return "null"
	}
	return *f
}

func bool01(b bool) string {
	if b {
		return "1"
	}
	return "0"
}
