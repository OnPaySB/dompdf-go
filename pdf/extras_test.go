package pdf

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The Cpdf extras dompdf never calls (encryption and AcroForm) are checked
// against the pinned PHP Cpdf the way harness/cmd/replay checks the writer:
// reference/extras.php builds two small documents with a fixed file identifier
// and this test rebuilds them through pdf.Cpdf and compares the uncompressed
// output byte for byte, plus the RC4 key-derivation vectors.

const extrasFileIdentifier = "0123456789abcdef0123456789abcdef"

var dateRe = regexp.MustCompile(`\(D:\d{8}`)

// normDates blanks the date-only CreationDate/ModDate values so a reference
// generated on another day still matches.
func normDates(b []byte) []byte {
	return dateRe.ReplaceAll(b, []byte("(D:00000000"))
}

func referenceDir(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

type cryptoVectors struct {
	FileIdentifier string `json:"fileIdentifier"`
	P              int    `json:"p"`
	O              string `json:"O"`
	U              string `json:"U"`
	Key            string `json:"key"`
}

func runExtrasPHP(t *testing.T) (form, enc []byte, crypto cryptoVectors) {
	t.Helper()
	root := referenceDir(t)
	out := t.TempDir()
	fontAfm := filepath.Join(root, "reference", "vendor", "dompdf", "dompdf", "lib", "fonts", "Helvetica.afm")
	script := filepath.Join(root, "reference", "extras.php")
	// the encrypted /CreationDate (D:Ymd) cannot be masked, so both sides date in UTC
	cmd := exec.Command("php", "-d", "date.timezone=UTC", script, out, fontAfm)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Skipf("php reference/extras.php unavailable: %v", err)
	}
	form, err := os.ReadFile(filepath.Join(out, "extras-form.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	enc, err = os.ReadFile(filepath.Join(out, "extras-enc.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	cb, err := os.ReadFile(filepath.Join(out, "extras-crypto.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(cb, &crypto); err != nil {
		t.Fatal(err)
	}
	return form, enc, crypto
}

// extrasFont selects the same core font the reference does.
func extrasFont(t *testing.T, c *Cpdf) {
	t.Helper()
	root := referenceDir(t)
	font := filepath.Join(root, "reference", "vendor", "dompdf", "dompdf", "lib", "fonts", "Helvetica.afm")
	c.SelectFont(font, true, true)
}

func buildFormDoc(t *testing.T) []byte {
	t.Helper()
	c := New([4]float64{0, 0, 612, 792}, false, "", "")
	c.FileIdentifier = extrasFileIdentifier
	extrasFont(t, c)
	c.AddForm(0, false)
	text := c.AddFormField(AcroformFieldText, "fullname", 100, 700, 300, 715,
		AcroformFieldMultiline, 12.0, []float64{0, 0, 0})
	c.SetFormFieldValue(text, "Ada Lovelace")
	choice := c.AddFormField(AcroformFieldChoice, "colour", 100, 650, 300, 665,
		AcroformFieldCombo, 10.0, []float64{0, 0, 0})
	c.SetFormFieldOpt(choice, []string{"red", "green", "blue"})
	return c.Output(true)
}

func buildEncDoc(t *testing.T) []byte {
	t.Helper()
	old := nowDate
	nowDate = func() string { return time.Now().UTC().Format("20060102") }
	defer func() { nowDate = old }()
	c := New([4]float64{0, 0, 612, 792}, false, "", "")
	c.FileIdentifier = extrasFileIdentifier
	extrasFont(t, c)
	c.SetEncryption("userpw", "ownerpw", []string{"print", "copy"})
	c.AddForm(0, false)
	secret := c.AddFormField(AcroformFieldText, "secret", 100, 700, 300, 715, 0, 12.0, []float64{0, 0, 0})
	c.SetFormFieldValue(secret, "top secret")
	return c.Output(true)
}

func TestExtrasAcroFormMatchesPHP(t *testing.T) {
	refForm, _, _ := runExtrasPHP(t)
	got := normDates(buildFormDoc(t))
	want := normDates(refForm)
	if !bytes.Equal(got, want) {
		t.Errorf("AcroForm document does not match PHP\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestExtrasEncryptionMatchesPHP(t *testing.T) {
	_, refEnc, _ := runExtrasPHP(t)
	got := normDates(buildEncDoc(t))
	want := normDates(refEnc)
	if !bytes.Equal(got, want) {
		t.Errorf("encrypted document does not match PHP\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

// TestEncryptionVectors checks the RC4 key derivation (o_encryption 'keys')
// in isolation: O, U and the 5 byte file key must match PHP's Cpdf.
func TestEncryptionVectors(t *testing.T) {
	_, _, want := runExtrasPHP(t)

	pad := []byte{
		0x28, 0xBF, 0x4E, 0x5E, 0x4E, 0x75, 0x8A, 0x41,
		0x64, 0x00, 0x4E, 0x56, 0xFF, 0xFA, 0x01, 0x08,
		0x2E, 0x2E, 0x00, 0xB6, 0xD0, 0x68, 0x3E, 0x80,
		0x2F, 0x0C, 0xA9, 0xFE, 0x64, 0x53, 0x69, 0x7A,
	}
	c := New([4]float64{0, 0, 612, 792}, false, "", "")
	owner := padPassword(pad, []byte("ownerpw"))
	user := padPassword(pad, []byte("userpw"))

	tmp := c.Md516(owner)
	c.ARC4Init(tmp[:5])
	o := c.ARC4(user)

	p := byte(0xc0 + 4 + 16) // print + copy
	u := append([]byte{}, user...)
	u = append(u, o...)
	u = append(u, p, 255, 255, 255)
	id, ok := hexToBytes(extrasFileIdentifier)
	if !ok {
		t.Fatal("bad file identifier")
	}
	u = append(u, id...)
	tmp = c.Md516(u)
	key := tmp[:5]
	c.ARC4Init(key)
	uv := c.ARC4(pad)

	if got := hex.EncodeToString(o); got != want.O {
		t.Errorf("O = %s, want %s", got, want.O)
	}
	if got := hex.EncodeToString(uv); got != want.U {
		t.Errorf("U = %s, want %s", got, want.U)
	}
	if got := hex.EncodeToString(key); got != want.Key {
		t.Errorf("key = %s, want %s", got, want.Key)
	}
	if got := strings.TrimSpace(want.FileIdentifier); got != extrasFileIdentifier {
		t.Errorf("reference file identifier = %s, want %s", got, extrasFileIdentifier)
	}
}
