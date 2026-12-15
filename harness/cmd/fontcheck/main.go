// Command fontcheck compares the Go TrueType subsetter (font/fontlib) with php-font-lib: it subsets each font
// with sample texts in both and compares the bytes.
//
//	go run ./harness/cmd/fontcheck
package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/onpaysb/dompdf-go/font/fontlib"
	"github.com/onpaysb/dompdf-go/harness/fixtures"
)

var samples = []string{
	"Hello, world",
	"Arimo regular text, 0123456789. Arimo bold text Arimo synthetic italic?",
	"Ąćęłńóśźż ÀÉÎÕÜ Ωμέγα Привет עברית العربية ✓ ✗ ★ → ∑ ∞ ﬁ ﬂ Ǆ ǅ",
	"Mono 0123456789 {}[] äöü ÅÆØ €£¥ “quotes” — … • ½ ¼ ‰",
}

func main() {
	root := fixtures.Root()
	fonts, _ := filepath.Glob(filepath.Join(root, "reference", "vendor", "dompdf", "dompdf", "lib", "fonts", "*.ttf"))
	more, _ := filepath.Glob(filepath.Join(root, "fixtures", "features", "fonts", "*.ttf"))
	fonts = append(fonts, more...)
	tmp, err := os.MkdirTemp("", "fontcheck")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)

	ok, failed := 0, 0
	for _, file := range fonts {
		data, err := os.ReadFile(file)
		if err != nil {
			panic(err)
		}
		// UFM metrics
		ufm := filepath.Join(tmp, "php.ufm")
		os.Remove(ufm)
		args := append(append([]string{}, fixtures.PHPArgs...), filepath.Join(root, "reference", "ufm.php"), file, ufm)
		if err := exec.Command("php", args...).Run(); err != nil {
			fmt.Printf("%-30s UFM PHP failed: %v\n", filepath.Base(file), err)
			failed++
		} else if f, err := fontlib.Parse(data); err != nil {
			fmt.Printf("%-30s UFM Go failed: %v\n", filepath.Base(file), err)
			failed++
		} else {
			want, _ := os.ReadFile(ufm)
			got := f.UFM()
			if bytes.Equal(got, want) {
				ok++
			} else {
				failed++
				wl, gl := strings.Split(string(want), "\n"), strings.Split(string(got), "\n")
				for i := range max(len(wl), len(gl)) {
					var a, b string
					if i < len(wl) {
						a = wl[i]
					}
					if i < len(gl) {
						b = gl[i]
					}
					if a != b {
						fmt.Printf("%-30s UFM line %d:\n    PHP: %.150q\n    Go:  %.150q\n", filepath.Base(file), i+1, a, b)
						break
					}
				}
			}
		}

		for i, s := range samples {
			// As Cpdf: the replacement and non-characters, the text, and a space
			codes := []int{0xFFFD, 0xFFFE, 0xFFFF}
			seen := map[int]bool{0xFFFD: true, 0xFFFE: true, 0xFFFF: true}
			for _, r := range s {
				if !seen[int(r)] {
					seen[int(r)] = true
					codes = append(codes, int(r))
				}
			}
			codes = append(codes, 32)
			sort.Ints(codes)
			list := make([]string, len(codes))
			for j, c := range codes {
				list[j] = strconv.Itoa(c)
			}

			out := filepath.Join(tmp, "php.ttf")
			os.Remove(out)
			args := append(append([]string{}, fixtures.PHPArgs...), filepath.Join(root, "reference", "subset.php"), file, out, strings.Join(list, ","))
			cmd := exec.Command("php", args...)
			cmd.Stderr = os.Stderr
			if err := cmd.Run(); err != nil {
				fmt.Printf("%-30s %d PHP failed: %v\n", filepath.Base(file), i, err)
				failed++
				continue
			}
			want, _ := os.ReadFile(out)

			f, err := fontlib.Parse(data)
			if err != nil {
				fmt.Printf("%-30s %d Go failed: %v\n", filepath.Base(file), i, err)
				failed++
				continue
			}
			f.SetSubset(codes)
			f.Reduce()
			got := f.Encode("OS/2")
			if bytes.Equal(got, want) {
				ok++
				continue
			}
			failed++
			n := 0
			for n < len(got) && n < len(want) && got[n] == want[n] {
				n++
			}
			fmt.Printf("%-30s sample %d differs at byte %d (PHP %d bytes, Go %d)\n", filepath.Base(file), i, n, len(want), len(got))
		}
	}
	fmt.Printf("\n%d OK, %d failed\n", ok, failed)
	if failed > 0 {
		os.Exit(1)
	}
}
