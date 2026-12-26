// Command layoutcheck compares the reflowed frame positions and sizes of
// every fixture between dompdf and Go: reference/layout.php against the Go
// pipeline (html.Load, frame.PrepareDOM, css.ApplyStyles, frame construction
// and decoration, then the layout package's reflow), the M9 done condition.
//
//	go run ./harness/cmd/layoutcheck [-filter]
//	go run ./harness/cmd/layoutcheck -dump <fixture>   (one dump, child mode)
//	go run ./harness/cmd/layoutcheck -render [filter]  (canvas calls against the PHP traces, M13)
//
// Each fixture runs in its own process on the Go side (and PHP runs one
// process per fixture anyway), because Style's defaults are initialised once
// per process from the document's default font.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/onpaysb/dompdf-go/harness/fixtures"
	"github.com/onpaysb/dompdf-go/pdf"
)

var (
	rootDir  string
	repoRoot string
	chroot   string
	fontDir  string
)

func main() {
	// layoutcheck compares the canvas calls dompdf makes, so it runs without the
	// image shortcuts (direct backgrounds are checked by appearance in parity)
	pdf.ImageShortcuts = false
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

	// -render: compare the renderers' canvas calls with the PHP traces
	if len(os.Args) > 1 && os.Args[1] == "-render" {
		renderMode = true
		os.Args = append(os.Args[:1], os.Args[2:]...)
	}

	// Child mode: dump one fixture
	if len(os.Args) >= 3 && os.Args[1] == "-dump" {
		os.Stdout.WriteString(goDump(os.Args[2]))
		return
	}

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
	var failList []string
	for _, file := range files {
		path := filepath.Join(root, filepath.FromSlash(file))
		// both sides start from the same font registration state
		os.Remove(filepath.Join(fontDir, "installed-fonts.json"))
		var want string
		if renderMode {
			want = phpRenderCalls(path)
		} else {
			want = runPHP(path)
		}
		os.Remove(filepath.Join(fontDir, "installed-fonts.json"))
		got := runGo(path)
		if want == got {
			ok++
			fmt.Printf("ok   %s\n", file)
			continue
		}
		failed++
		failList = append(failList, file)
		fmt.Printf("FAIL %s\n", file)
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
	for _, f := range failList {
		fmt.Printf("failed: %s\n", f)
	}
	fmt.Printf("\n%d OK, %d failed\n", ok, failed)
	if failed > 0 {
		os.Exit(1)
	}
}

func runPHP(fixture string) string {
	args := append(append([]string{}, fixtures.PHPArgs...), filepath.Join(repoRoot, "reference", "layout.php"), fixture)
	cmd := exec.Command("php", args...)
	out, err := cmd.Output()
	if err != nil {
		msg := fmt.Sprintf("__php error: %v__\n", err)
		if ee, ok := err.(*exec.ExitError); ok {
			msg += string(ee.Stderr)
		}
		return msg
	}
	return string(out)
}

// runGo runs this binary in child mode on one fixture.
func runGo(fixture string) string {
	exe, err := os.Executable()
	if err != nil {
		panic(err)
	}
	args := []string{"-dump", fixture}
	if renderMode {
		args = append([]string{"-render"}, args...)
	}
	cmd := exec.Command(exe, args...)
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), "DOMPDF_GO_LAYOUTCHECK_CHILD=1")
	out, err := cmd.Output()
	if err != nil {
		return fmt.Sprintf("__go error: %v__\n%s", err, out)
	}
	return string(out)
}
