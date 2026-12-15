// Package fixtures finds fixture HTML files and runs the PHP and Go renderers on them.
package fixtures

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Timing is what reference/render.php and cmd/dompdf print as JSON.
type Timing struct {
	FirstMs  float64  `json:"first_ms"`
	MedianMs float64  `json:"median_ms"`
	MinMs    float64  `json:"min_ms"`
	Runs     int      `json:"runs"`
	Bytes    int      `json:"bytes"`
	PeakMB   float64  `json:"peak_mb"`
	Warnings []string `json:"warnings"`
}

// Root returns the repository root: the nearest parent directory with go.mod.
func Root() string {
	dir, _ := os.Getwd()
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			return dir
		}
	}
}

// Find lists fixture HTML files under root/fixtures whose path contains filter, sorted.
func Find(root, filter string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(filepath.Join(root, "fixtures"), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !(strings.HasSuffix(p, ".html") || strings.HasSuffix(p, ".htm")) {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if filter == "" || strings.Contains(rel, filter) {
			out = append(out, rel)
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

// PHPArgs are the PHP flags for the reference: OPcache on, JIT off, as in PLAN.md.
var PHPArgs = []string{"-d", "zend_extension=opcache", "-d", "opcache.enable_cli=1", "-d", "memory_limit=1G"}

// RenderPHP renders a fixture with the pinned dompdf into out.
func RenderPHP(root, fixture, out string, runs int) (Timing, error) {
	args := append(append([]string{}, PHPArgs...), filepath.Join(root, "reference", "render.php"), filepath.Join(root, fixture), out, fmt.Sprintf("--runs=%d", runs))
	return run(exec.Command("php", args...))
}

// GoBinary is the path of the built cmd/dompdf.
func GoBinary(root string) string {
	name := "dompdf"
	if os.PathSeparator == '\\' {
		name += ".exe"
	}
	return filepath.Join(root, "out", name)
}

// BuildGo builds cmd/dompdf into out/.
func BuildGo(root string) error {
	goTool := "go"
	if _, err := exec.LookPath(goTool); err != nil {
		goTool = filepath.Join(runtime.GOROOT(), "bin", "go")
	}
	cmd := exec.Command(goTool, "build", "-o", GoBinary(root), "./cmd/dompdf")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("go build: %v: %s", err, out)
	}
	return nil
}

// RenderGo renders a fixture with cmd/dompdf into out.
func RenderGo(root, fixture, out string, runs int) (Timing, error) {
	return run(exec.Command(GoBinary(root), filepath.Join(root, fixture), out, fmt.Sprintf("--runs=%d", runs)))
}

func run(cmd *exec.Cmd) (Timing, error) {
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if len(msg) > 300 {
			msg = msg[:300] + "…"
		}
		return Timing{}, fmt.Errorf("%v: %s", err, msg)
	}
	var t Timing
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &t); err != nil {
		return t, fmt.Errorf("bad timing output: %v", err)
	}
	return t, nil
}

// OutPath is where a fixture's rendered PDF goes: out/<side>/<fixture path>.pdf.
func OutPath(root, side, fixture string) string {
	p := filepath.Join(root, "out", side, filepath.FromSlash(strings.TrimSuffix(strings.TrimSuffix(fixture, ".html"), ".htm")+".pdf"))
	os.MkdirAll(filepath.Dir(p), 0o755)
	return p
}
