// Command warningscheck compares the $_dompdf_warnings messages of a document
// between PHP's dompdf and the Go pipeline, in recording order: it renders each
// corpus fixture and each crafted invalid input through reference/warnings.php
// and its own Go run and diffs the warning lists. It covers the M16 warnings
// task (Helpers::record_warnings and every site that records into the global).
//
//	go run ./harness/cmd/warningscheck [-filter <substring>]
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/onpaysb/dompdf-go/harness/fixtures"
)

func main() {
	filter := ""
	renderMode := false
	for i := 1; i < len(os.Args); i++ {
		if os.Args[i] == "-filter" && i+1 < len(os.Args) {
			filter = os.Args[i+1]
			i++
		}
		if os.Args[i] == "-render" {
			renderMode = true
		}
	}

	root = fixtures.Root()
	rootDir = phpRealpath(filepath.Join(root, "reference", "vendor", "dompdf", "dompdf"))
	fontDir = filepath.Join(root, "reference", "fonts")

	if renderMode {
		debugRender()
		return
	}

	var tests []string
	corpus, err := fixtures.Find(root, filter)
	if err != nil {
		panic(err)
	}
	tests = append(tests, corpus...)
	if filter == "" {
		entries, _ := os.ReadDir(filepath.Join(root, "harness", "cmd", "warningscheck", "testdata"))
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".html") {
				tests = append(tests, filepath.Join("harness", "cmd", "warningscheck", "testdata", e.Name()))
			}
		}
	}

	ok, failed, totalPHP, totalGo := 0, 0, 0, 0
	for _, fixture := range tests {
		want := runPHP(root, fixture)
		got := goWarnings(filepath.Join(root, fixture))
		totalPHP += len(want)
		totalGo += len(got)
		if equalStrings(want, got) {
			ok++
			continue
		}
		failed++
		if failed <= 15 {
			fmt.Printf("%s:\n", fixture)
			n := len(want)
			if len(got) > n {
				n = len(got)
			}
			for i := 0; i < n; i++ {
				var a, b string
				if i < len(want) {
					a = want[i]
				}
				if i < len(got) {
					b = got[i]
				}
				mark := "  "
				if a != b {
					mark = "!!"
				}
				fmt.Printf("%s %2d PHP: %.200q\n%s    Go:  %.200q\n", mark, i+1, a, mark, b)
			}
		}
	}
	fmt.Printf("%d/%d fixtures identical (%d PHP warnings, %d Go warnings recorded)\n", ok, ok+failed, totalPHP, totalGo)
	if failed > 0 {
		os.Exit(1)
	}
}

// runPHP renders a fixture with the pinned dompdf and returns its
// $_dompdf_warnings in recording order.
func runPHP(root, fixture string) []string {
	args := append(append([]string{}, fixtures.PHPArgs...),
		filepath.Join(root, "reference", "warnings.php"), filepath.Join(root, fixture))
	cmd := exec.Command("php", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "php warnings.php %s failed: %v\n%s\n", fixture, err, stderr.String())
		os.Exit(1)
	}
	var res struct {
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		panic(err)
	}
	return res.Warnings
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
