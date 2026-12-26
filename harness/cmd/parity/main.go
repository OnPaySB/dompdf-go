// Command parity renders every fixture with PHP dompdf and with dompdf-go, compares the PDFs and
// writes harness/report.md.
//
//	go run ./harness/cmd/parity [-filter substr] [-raster] [-max N]
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/onpaysb/dompdf-go/harness/fixtures"
	"github.com/onpaysb/dompdf-go/harness/mdtable"
	"github.com/onpaysb/dompdf-go/harness/pdfnorm"
	"github.com/onpaysb/dompdf-go/harness/pdfread"
	"github.com/onpaysb/dompdf-go/harness/raster"
)

type row struct {
	fixture string
	status  string // pass, fail, error
	note    string
	diffs   []pdfnorm.Diff
}

func main() {
	filter := flag.String("filter", "", "only fixtures whose path contains this")
	doRaster := flag.Bool("raster", false, "also compare rasterised pages (pdftoppm)")
	max := flag.Int("max", 5, "differences kept per fixture")
	self := flag.Bool("self", false, "compare PHP against a second PHP render (harness self-check)")
	report := flag.String("report", "harness/report.md", "report path, relative to the repository root; empty to skip")
	flag.Parse()

	root := fixtures.Root()
	list, err := fixtures.Find(root, *filter)
	if err != nil || len(list) == 0 {
		fmt.Fprintln(os.Stderr, "no fixtures:", err)
		os.Exit(2)
	}
	goOK := true
	if !*self {
		if err := fixtures.BuildGo(root); err != nil {
			fmt.Fprintln(os.Stderr, err)
			goOK = false
		}
	}

	var rows []row
	pass := 0
	for _, f := range list {
		r := row{fixture: f}
		phpOut := fixtures.OutPath(root, "php", f)
		if _, err := fixtures.RenderPHP(root, f, phpOut, 1); err != nil {
			r.status, r.note = "error", "PHP: "+err.Error()
			rows = append(rows, r)
			fmt.Printf("%-50s %s\n", f, r.status)
			continue
		}
		side := "go"
		if *self {
			side = "php2"
		}
		actual := fixtures.OutPath(root, side, f)
		var rerr error
		switch {
		case *self:
			_, rerr = fixtures.RenderPHP(root, f, actual, 1)
		case !goOK:
			rerr = fmt.Errorf("build failed")
		default:
			_, rerr = fixtures.RenderGo(root, f, actual, 1)
		}
		if rerr != nil {
			r.status, r.note = "error", "Go: "+rerr.Error()
		} else {
			r = compare(r, phpOut, actual, *max, *doRaster)
		}
		if r.status == "pass" {
			pass++
		}
		rows = append(rows, r)
		fmt.Printf("%-50s %s %s\n", f, r.status, firstLine(r.note))
	}
	fmt.Printf("\n%d/%d fixtures pass\n", pass, len(rows))
	if *report != "" && !*self && *filter == "" {
		writeReport(filepath.Join(root, *report), rows, pass)
	}
	if pass != len(rows) {
		os.Exit(1)
	}
}

func compare(r row, expected, actual string, max int, doRaster bool) row {
	el, err := normalize(expected)
	if err != nil {
		r.status, r.note = "error", "reading PHP PDF: "+err.Error()
		return r
	}
	al, err := normalize(actual)
	if err != nil {
		r.status, r.note = "error", "reading Go PDF: "+err.Error()
		return r
	}
	res := pdfnorm.Compare(el, al, pdfnorm.DefaultTolerances, max)
	r.diffs = res.Diffs
	if res.OK() {
		r.status = "pass"
		r.note = fmt.Sprintf("%d lines", res.Lines)
		if res.Appearance > 0 {
			r.note += fmt.Sprintf(", %d image(s) by appearance", res.Appearance)
		}
	} else {
		r.status = "fail"
		r.note = fmt.Sprintf("%d+ differences in %d lines", len(res.Diffs), res.Lines)
	}
	if doRaster {
		rr, err := raster.Compare(expected, actual, 100)
		switch {
		case err != nil:
			r.note += "; raster error: " + err.Error()
		case rr.PageMismatch || rr.Ratio() > 0.001:
			r.status = "fail"
			r.note += fmt.Sprintf("; raster %.3f%% differ", rr.Ratio()*100)
		default:
			r.note += fmt.Sprintf("; raster %.3f%%", rr.Ratio()*100)
		}
	}
	return r
}

func normalize(path string) ([]pdfnorm.Line, error) {
	doc, err := pdfread.Open(path)
	if err != nil {
		return nil, err
	}
	lines, err := pdfnorm.Normalize(doc)
	return pdfnorm.CollapseSVG(lines), err
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func writeReport(path string, rows []row, pass int) {
	var b strings.Builder
	fmt.Fprintf(&b, "# Parity report\n\nGenerated %s by `go run ./harness/cmd/parity`. %d of %d fixtures pass.\n\n", time.Now().Format("2006-01-02 15:04"), pass, len(rows))
	b.WriteString("| Fixture | Status | Note |\n| --- | --- | --- |\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "| `%s` | %s | %s |\n", r.fixture, r.status, strings.ReplaceAll(firstLine(r.note), "|", "\\|"))
	}
	for _, r := range rows {
		if len(r.diffs) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n## `%s`\n\n```\n", r.fixture)
		for _, d := range r.diffs {
			b.WriteString(d.String() + "\n")
		}
		b.WriteString("```\n")
	}
	os.WriteFile(path, []byte(mdtable.Format(b.String())), 0o644)
}
