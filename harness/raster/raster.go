// Package raster is the parity harness's backstop: it rasterises two PDFs with pdftoppm and
// counts the pixels that differ.
//
// pdftoppm runs locally when it's on PATH, otherwise on the host in DOMPDF_GO_RASTER_SSH, over ssh.
package raster

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Result is the pixel comparison of two PDFs.
type Result struct {
	Pages        int
	Pixels       int
	DiffPixels   int
	PageMismatch bool // different page counts or sizes
}

// Ratio is the share of differing pixels.
func (r Result) Ratio() float64 {
	if r.Pixels == 0 {
		return 0
	}
	return float64(r.DiffPixels) / float64(r.Pixels)
}

// Compare rasterises both PDFs at dpi and compares them pixel by pixel. A pixel differs when
// any channel differs by more than 8 (out of 255), which ignores anti-aliasing noise.
func Compare(expected, actual string, dpi int) (Result, error) {
	dir, err := os.MkdirTemp("", "dompdf-go-raster-")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(dir)
	ep, err := rasterise(expected, filepath.Join(dir, "e"), dpi)
	if err != nil {
		return Result{}, err
	}
	ap, err := rasterise(actual, filepath.Join(dir, "a"), dpi)
	if err != nil {
		return Result{}, err
	}
	res := Result{Pages: len(ep)}
	if len(ep) != len(ap) {
		res.PageMismatch = true
	}
	for i := 0; i < len(ep) && i < len(ap); i++ {
		a, err := load(ep[i])
		if err != nil {
			return res, err
		}
		b, err := load(ap[i])
		if err != nil {
			return res, err
		}
		if a.Bounds() != b.Bounds() {
			res.PageMismatch = true
			continue
		}
		r := a.Bounds()
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				res.Pixels++
				r1, g1, b1, _ := a.At(x, y).RGBA()
				r2, g2, b2, _ := b.At(x, y).RGBA()
				if far(r1, r2) || far(g1, g2) || far(b1, b2) {
					res.DiffPixels++
				}
			}
		}
	}
	return res, nil
}

func far(a, b uint32) bool {
	a, b = a>>8, b>>8
	if a > b {
		return a-b > 8
	}
	return b-a > 8
}

func load(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return png.Decode(f)
}

// rasterise writes prefix-N.png files and returns them in page order.
func rasterise(pdf, prefix string, dpi int) ([]string, error) {
	if _, err := exec.LookPath("pdftoppm"); err == nil {
		out, err := exec.Command("pdftoppm", "-r", fmt.Sprint(dpi), "-png", pdf, prefix).CombinedOutput()
		if err != nil {
			return nil, fmt.Errorf("pdftoppm: %v: %s", err, out)
		}
	} else if err := remote(pdf, prefix, dpi); err != nil {
		return nil, err
	}
	files, _ := filepath.Glob(prefix + "-*.png")
	sort.Slice(files, func(i, j int) bool {
		if len(files[i]) != len(files[j]) {
			return len(files[i]) < len(files[j])
		}
		return files[i] < files[j]
	})
	if len(files) == 0 {
		return nil, fmt.Errorf("pdftoppm produced no pages for %s", pdf)
	}
	return files, nil
}

func remote(pdf, prefix string, dpi int) error {
	host := os.Getenv("DOMPDF_GO_RASTER_SSH")
	if host == "" {
		return fmt.Errorf("pdftoppm isn't on PATH, and DOMPDF_GO_RASTER_SSH isn't set")
	}
	rdir := "/tmp/dompdf-go-raster-" + filepath.Base(filepath.Dir(prefix)) + "-" + filepath.Base(prefix)
	script := fmt.Sprintf("rm -rf %[1]s && mkdir -p %[1]s && cat > %[1]s/in.pdf && pdftoppm -r %[2]d -png %[1]s/in.pdf %[1]s/p >&2 && tar -C %[1]s -cf - $(cd %[1]s && ls p-*.png) && rm -rf %[1]s", rdir, dpi)
	in, err := os.ReadFile(pdf)
	if err != nil {
		return err
	}
	cmd := exec.Command("ssh", "-o", "BatchMode=yes", host, script)
	cmd.Stdin = bytes.NewReader(in)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	tarData, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("remote pdftoppm on %s: %v: %s", host, err, strings.TrimSpace(stderr.String()))
	}
	return untarPNGs(tarData, prefix)
}
