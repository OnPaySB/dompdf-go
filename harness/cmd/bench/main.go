// Command bench times PHP dompdf and dompdf-go on the fixtures and writes harness/bench.md.
//
//	go run ./harness/cmd/bench [-filter substr] [-runs 21]
//
// Times are warm medians: each renderer renders the fixture runs+1 times in one process and the
// first (cold) run is reported separately.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/onpaysb/dompdf-go/harness/fixtures"
)

func main() {
	filter := flag.String("filter", "onpay/", "only fixtures whose path contains this")
	runs := flag.Int("runs", 21, "warm runs per fixture")
	report := flag.String("report", "harness/bench.md", "report path, relative to the repository root; empty to skip")
	flag.Parse()

	root := fixtures.Root()
	list, err := fixtures.Find(root, *filter)
	if err != nil || len(list) == 0 {
		fmt.Fprintln(os.Stderr, "no fixtures:", err)
		os.Exit(2)
	}
	goErr := fixtures.BuildGo(root)

	var b strings.Builder
	fmt.Fprintf(&b, "# Benchmark\n\nGenerated %s by `go run ./harness/cmd/bench -runs %d`. PHP %s with OPcache (no JIT), dompdf 3.1.6 unpatched. Warm median of %d runs; cold is the first render in a fresh process.\n\n", time.Now().Format("2006-01-02 15:04"), *runs, phpVersion(), *runs)
	b.WriteString("| Fixture | PHP warm | PHP cold | PHP peak | Go warm | Go cold | Go peak | Speed-up |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	logSum, n, minSpeed := 0.0, 0, math.Inf(1)
	for _, f := range list {
		php, perr := fixtures.RenderPHP(root, f, fixtures.OutPath(root, "php", f), *runs+1)
		var g fixtures.Timing
		gerr := goErr
		if gerr == nil {
			g, gerr = fixtures.RenderGo(root, f, fixtures.OutPath(root, "go", f), *runs+1)
		}
		cell := func(t fixtures.Timing, err error) (string, string, string) {
			if err != nil {
				return "—", "—", "—"
			}
			return ms(t.MedianMs), ms(t.FirstMs), fmt.Sprintf("%.1f MB", t.PeakMB)
		}
		pw, pc, pp := cell(php, perr)
		gw, gc, gp := cell(g, gerr)
		speed := "—"
		if perr == nil && gerr == nil && g.MedianMs > 0 {
			s := php.MedianMs / g.MedianMs
			speed = fmt.Sprintf("%.1f×", s)
			logSum += math.Log(s)
			n++
			minSpeed = math.Min(minSpeed, s)
		}
		fmt.Fprintf(&b, "| `%s` | %s | %s | %s | %s | %s | %s | %s |\n", f, pw, pc, pp, gw, gc, gp, speed)
		fmt.Printf("%-40s php %s  go %s  %s\n", f, pw, gw, speed)
	}
	if n > 0 {
		fmt.Fprintf(&b, "\nGeometric mean speed-up: **%.1f×** over %d fixtures; slowest fixture %.1f×. Goal: at least 5× on every fixture and on the mean.\n", math.Exp(logSum/float64(n)), n, minSpeed)
	} else {
		b.WriteString("\nNo Go timings yet")
		if goErr != nil {
			b.WriteString(" (cmd/dompdf: " + firstLine(goErr.Error()) + ")")
		}
		b.WriteString(".\n")
	}
	fmt.Print("\n" + b.String()[strings.LastIndex(b.String(), "\n\n")+2:])
	if *report != "" {
		os.WriteFile(filepath.Join(root, *report), []byte(b.String()), 0o644)
	}
}

func ms(v float64) string { return fmt.Sprintf("%.1f ms", v) }

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func phpVersion() string {
	out, err := execOutput("php", "-r", "echo PHP_VERSION;")
	if err != nil {
		return "?"
	}
	return out
}
