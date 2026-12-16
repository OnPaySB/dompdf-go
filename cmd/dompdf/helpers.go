// Small helpers for the CLI and worker drivers.

package main

import (
	"io"
	"os"

	"github.com/onpaysb/dompdf-go/pdf"
)

func strPtr(s string) *string { return &s }

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func rgbColor(r, g, b float64) pdf.CanvasColor {
	return pdf.CanvasColor{Color: pdf.RGB(r, g, b)}
}

// elem returns list[i], or nil past its end.
func elem(list []any, i int) any {
	if i < len(list) {
		return list[i]
	}
	return nil
}

func readAll(f *os.File) ([]byte, error) { return io.ReadAll(f) }
