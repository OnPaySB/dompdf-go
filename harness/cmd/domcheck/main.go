// Command domcheck compares the Go HTML loading (html package) with dompdf's: it dumps the DOM
// of every fixture through reference/dom.php and through Go's html.Load and diffs the dumps.
//
//	go run ./harness/cmd/domcheck [-filter]
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/onpaysb/dompdf-go/harness/fixtures"
	"github.com/onpaysb/dompdf-go/html"
)

func main() {
	root := fixtures.Root()
	filter := ""
	if len(os.Args) > 2 && os.Args[1] == "-filter" {
		filter = os.Args[2]
	} else if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		filter = os.Args[1]
	}

	dump := false
	mmStage := false
	for _, a := range os.Args[1:] {
		if a == "-dump" {
			dump = true
		}
		if a == "-mm" {
			mmStage = true
		}
	}

	files, err := fixtures.Find(root, filter)
	if err != nil {
		panic(err)
	}

	if dump {
		for _, file := range files {
			src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
			if err != nil {
				panic(err)
			}
			if mmStage {
				fmt.Print(html.Parse(src).Dump())
			} else {
				fmt.Print(html.Load(src, "").Dump())
			}
		}
		return
	}

	ok, failed := 0, 0
	for _, file := range files {
		path := filepath.Join(root, filepath.FromSlash(file))
		want := runPHP(root, path)
		src, err := os.ReadFile(path)
		if err != nil {
			panic(err)
		}
		got := html.Load(src, "").Dump()

		if want == got {
			ok++
			continue
		}
		failed++
		if failed <= 20 {
			fmt.Printf("=== %s\n", file)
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
	}
	fmt.Printf("\n%d OK, %d failed\n", ok, failed)
	if failed > 0 {
		os.Exit(1)
	}
}

func runPHP(root, fixture string) string {
	args := append(append([]string{}, fixtures.PHPArgs...), filepath.Join(root, "reference", "dom.php"), fixture)
	cmd := exec.Command("php", args...)
	out, err := cmd.Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "php dom.php %s failed: %v\n", fixture, err)
		os.Exit(1)
	}
	return string(out)
}
