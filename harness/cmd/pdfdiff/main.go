// Command pdfdiff compares two PDFs for parity, or dumps one PDF's normalised description.
//
//	pdfdiff expected.pdf actual.pdf   compare; exit status 1 on differences
//	pdfdiff -dump file.pdf            print the normalised description
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/onpaysb/dompdf-go/harness/pdfnorm"
	"github.com/onpaysb/dompdf-go/harness/pdfread"
)

func main() {
	dump := flag.Bool("dump", false, "print the normalised description of one PDF")
	max := flag.Int("max", 20, "maximum differences to show (0 for all)")
	textTol := flag.Float64("text-tol", pdfnorm.DefaultTolerances.TextTol, "tolerance for text positions, in points")
	flag.Parse()

	if *dump {
		if flag.NArg() != 1 {
			fail("usage: pdfdiff -dump file.pdf")
		}
		lines := load(flag.Arg(0))
		for _, l := range lines {
			fmt.Println(l.String())
		}
		return
	}
	if flag.NArg() != 2 {
		fail("usage: pdfdiff [-max N] expected.pdf actual.pdf")
	}
	tol := pdfnorm.DefaultTolerances
	tol.TextTol = *textTol
	res := pdfnorm.Compare(load(flag.Arg(0)), load(flag.Arg(1)), tol, *max)
	if res.OK() {
		fmt.Printf("OK: %d lines match\n", res.Lines)
		return
	}
	fmt.Printf("DIFFERENT: %d difference(s) shown, %d expected lines\n", len(res.Diffs), res.Lines)
	for _, d := range res.Diffs {
		fmt.Println(d.String())
	}
	os.Exit(1)
}

func load(path string) []pdfnorm.Line {
	doc, err := pdfread.Open(path)
	if err != nil {
		fail(fmt.Sprintf("%s: %v", path, err))
	}
	lines, err := pdfnorm.Normalize(doc)
	if err != nil {
		fail(fmt.Sprintf("%s: %v", path, err))
	}
	return lines
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(2)
}
