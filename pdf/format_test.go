package pdf

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"math"
	"os"
	"strings"
	"testing"
)

// TestPHPFloat checks number formatting against values printed by PHP 8.3 (testdata/phpfloat.tsv:
// float bits, (string) cast, %.3F, %.1F, %.4F).
func TestPHPFloat(t *testing.T) {
	f, err := os.Open("testdata/phpfloat.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		cols := strings.Split(sc.Text(), "\t")
		raw, _ := hex.DecodeString(cols[0])
		v := math.Float64frombits(binary.BigEndian.Uint64(raw))
		if got := PHPFloat(v); got != cols[1] {
			t.Errorf("PHPFloat(%v) = %q, PHP %q", v, got, cols[1])
		}
		for i, prec := range []int{3, 1, 4} {
			if got := string(appendF(nil, v, prec)); got != cols[2+i] {
				t.Errorf("%%.%dF of %v = %q, PHP %q", prec, v, got, cols[2+i])
			}
		}
		n++
	}
	if n < 1000 {
		t.Fatalf("only %d values", n)
	}
}
