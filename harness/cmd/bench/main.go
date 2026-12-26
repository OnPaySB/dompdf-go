// Command bench times PHP dompdf and dompdf-go on the fixtures and writes harness/bench.md.
//
//	go run ./harness/cmd/bench [-filter substr[,substr...]] [-runs 21] [-php-from harness/bench.md]
//
// Times are warm medians: each renderer renders the fixture runs+1 times in one process and the
// first (cold) run is reported separately. With -php-from, the PHP columns are copied from an
// earlier report and only Go is timed; fixtures missing from it are timed in PHP as usual.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/onpaysb/dompdf-go/harness/fixtures"
	"github.com/onpaysb/dompdf-go/harness/mdtable"
)

func main() {
	filter := flag.String("filter", "onpay/,mylink/,onsend/,oncert/", "only fixtures whose path contains one of these comma-separated parts")
	runs := flag.Int("runs", 21, "warm runs per fixture")
	report := flag.String("report", "harness/bench.md", "report path, relative to the repository root; empty to skip")
	phpFrom := flag.String("php-from", "", "reuse the PHP columns of this earlier report, relative to the repository root, and time only Go")
	flag.Parse()

	root := fixtures.Root()
	var list []string
	var err error
	for _, part := range strings.Split(*filter, ",") {
		var found []string
		if found, err = fixtures.Find(root, part); err != nil {
			break
		}
		list = append(list, found...)
	}
	if err != nil || len(list) == 0 {
		fmt.Fprintln(os.Stderr, "no fixtures:", err)
		os.Exit(2)
	}
	goErr := fixtures.BuildGo(root)

	var baseline map[string]phpRow
	baselineFrom := ""
	if *phpFrom != "" {
		if baseline, baselineFrom, err = readBaseline(filepath.Join(root, *phpFrom)); err != nil {
			fmt.Fprintln(os.Stderr, "php-from:", err)
			os.Exit(2)
		}
	}

	var b strings.Builder
	command := fmt.Sprintf("go run ./harness/cmd/bench -runs %d", *runs)
	if *phpFrom != "" {
		command += " -php-from " + *phpFrom
	}
	fmt.Fprintf(&b, "# Benchmark\n\nGenerated %s by `%s`. PHP %s with OPcache (no JIT), stock dompdf 3.1.6. Warm median of %d runs; cold is the first render in a fresh process.", time.Now().Format("2006-01-02 15:04"), command, phpVersion(), *runs)
	if *phpFrom != "" {
		fmt.Fprintf(&b, " PHP columns from `%s` (%s); only Go was timed.", *phpFrom, baselineFrom)
	}
	b.WriteString("\n\n")
	b.WriteString("| Fixture | PHP warm | PHP cold | PHP peak | Go warm | Go cold | Go peak | Speed-up |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	logSum, n, minSpeed := 0.0, 0, math.Inf(1)
	for _, f := range list {
		var php fixtures.Timing
		var perr error
		var reused *phpRow
		if row, ok := baseline[f]; ok {
			php, reused = fixtures.Timing{MedianMs: row.warmMs}, &row
		} else {
			php, perr = fixtures.RenderPHP(root, f, fixtures.OutPath(root, "php", f), *runs+1)
		}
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
		if reused != nil {
			pw, pc, pp = reused.warm, reused.cold, reused.peak
		}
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
		os.WriteFile(filepath.Join(root, *report), []byte(mdtable.Format(b.String())), 0o644)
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

// phpRow is a fixture's PHP columns in an earlier report.
type phpRow struct {
	warm, cold, peak string
	warmMs           float64
}

// readBaseline reads the PHP columns of an earlier report, keyed by fixture, and
// the date it was generated.
func readBaseline(path string) (map[string]phpRow, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()

	rows := map[string]phpRow{}
	generated := "undated"
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if rest, ok := strings.CutPrefix(line, "Generated "); ok {
			if i := strings.Index(rest, " by "); i > 0 {
				generated = "generated " + rest[:i]
			}
			// A report that reused PHP columns keeps the date they were timed
			if _, from, ok := strings.Cut(rest, " PHP columns from `"); ok {
				if _, date, ok := strings.Cut(from, "` ("); ok {
					if j := strings.Index(date, ")"); j > 0 {
						generated = date[:j]
					}
				}
			}
			continue
		}
		cells := strings.Split(line, "|")
		if len(cells) < 10 || !strings.HasPrefix(strings.TrimSpace(cells[1]), "`fixtures/") {
			continue
		}
		fixture := strings.Trim(strings.TrimSpace(cells[1]), "`")
		warm := strings.TrimSpace(cells[2])
		warmMs, err := strconv.ParseFloat(strings.TrimSuffix(warm, " ms"), 64)
		if err != nil {
			// A fixture PHP failed on is timed again
			continue
		}
		rows[fixture] = phpRow{warm: warm, cold: strings.TrimSpace(cells[3]), peak: strings.TrimSpace(cells[4]), warmMs: warmMs}
	}
	if err := scanner.Err(); err != nil {
		return nil, "", err
	}
	if len(rows) == 0 {
		return nil, "", fmt.Errorf("no PHP timings in %s", path)
	}
	return rows, generated, nil
}
