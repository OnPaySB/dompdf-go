// Cpdf extras dompdf never calls: document encryption (Cpdf::setEncryption,
// the RC4 engine of ARC4_init/ARC4 and the permission bits) and the key
// derivation of o_encryption 'keys'.
//
// The engine is key-length agnostic (40 and 128 bit RC4 keys); setEncryption
// derives the 40 bit V1/R2 keys exactly as Cpdf.php does. The per-document
// state lives in a side table keyed by the Cpdf, so the shared Cpdf struct
// gains no fields and unencrypted documents are untouched.
//
// The hooks the object writers call (EncStr, EncData, EncBegin) are no-ops
// until SetEncryption runs; they sit exactly where Cpdf.php branches on
// $this->encrypted inside the o_* writers.
package pdf

import (
	"crypto/md5"
	"strconv"
	"sync"
)

// encState is the encryption state of one document: Cpdf::$arc4_objnum,
// $encrypted, $encryptionKey, the $arc4 permutation of ARC4_init and
// $acroFormId of the AcroForm extras.
type encState struct {
	arc4ObjNum    int
	encrypted     bool
	encryptionKey []byte
	arc4          [256]byte
	acroFormID    int
}

var encStates = struct {
	mu sync.Mutex
	m  map[*Cpdf]*encState
}{m: map[*Cpdf]*encState{}}

// enc returns (or creates) the document's state.
func (c *Cpdf) enc() *encState {
	encStates.mu.Lock()
	defer encStates.mu.Unlock()
	e := encStates.m[c]
	if e == nil {
		e = &encState{}
		encStates.m[c] = e
	}
	return e
}

// encStateReadOnly returns the state when the document has one.
func (c *Cpdf) encStateReadOnly() *encState {
	encStates.mu.Lock()
	defer encStates.mu.Unlock()
	return encStates.m[c]
}

// SetEncryption is Cpdf::setEncryption: turns encryption on and sets the user
// and owner passwords and the user permissions (print, modify, copy, add),
// as the $pc names of PHP's option map.
func (c *Cpdf) SetEncryption(userPass, ownerPass string, permissions []string) {
	p := 0xc0 // bindec("11000000")
	options := map[string]int{"print": 4, "modify": 8, "copy": 16, "add": 32}
	for _, v := range permissions {
		if bit, ok := options[v]; ok {
			p += bit
		}
	}
	if ownerPass == "" {
		ownerPass = userPass
	}
	e := c.enc()
	if e.arc4ObjNum == 0 {
		// then the block does not exist already, add it
		c.numObj++
		e.arc4ObjNum = c.numObj
		c.setObject(c.numObj, &encryptionObj{user: userPass, owner: ownerPass, p: p})
	}
}

// Md516 is Cpdf::md5_16: the raw 16 byte md5 digest.
func (c *Cpdf) Md516(s []byte) []byte {
	sum := md5.Sum(s)
	return sum[:]
}

// ARC4Init is Cpdf::ARC4_init: the RC4 key schedule. The key length is free
// (the 40 bit and 128 bit RC4 keys of the PDF specification both work).
func (c *Cpdf) ARC4Init(key []byte) {
	e := c.enc()
	e.arc4 = [256]byte{}
	if len(key) == 0 {
		return
	}
	var k [256]byte
	for i := 0; i < 256; i++ {
		k[i] = key[i%len(key)]
		e.arc4[i] = byte(i)
	}
	j := 0
	for i := 0; i < 256; i++ {
		t := e.arc4[i]
		j = (j + int(t) + int(k[i])) % 256
		e.arc4[i] = e.arc4[j]
		e.arc4[j] = t
	}
}

// ARC4 is Cpdf::ARC4: one RC4 pass over text. As in PHP every call restarts
// the PRGA (a = 0, b = 0) on a copy of the schedule of the last ARC4_init.
func (c *Cpdf) ARC4(text []byte) []byte {
	e := c.enc()
	a, b := 0, 0
	s := e.arc4
	out := make([]byte, len(text))
	for i := 0; i < len(text); i++ {
		a = (a + 1) % 256
		t := s[a]
		b = (b + int(t)) % 256
		s[a] = s[b]
		s[b] = t
		k := s[(int(s[a])+int(s[b]))%256]
		out[i] = text[i] ^ k
	}
	return out
}

// EncryptInit is Cpdf::encryptInit: the per-object RC4 key of the PDF
// specification (the file key, the object number and the generation).
func (c *Cpdf) EncryptInit(id int) {
	e := c.enc()
	tmp := append([]byte{}, e.encryptionKey...)
	hex := strconv.FormatInt(int64(id), 16)
	for len(hex) < 6 {
		hex = "0" + hex
	}
	nibble := func(at int) byte {
		return byte(hexNibble(hex[at])<<4 | hexNibble(hex[at+1]))
	}
	tmp = append(tmp, nibble(4), nibble(2), nibble(0), 0, 0)
	key := c.Md516(tmp)
	c.ARC4Init(key[:10])
}

func hexNibble(b byte) int {
	switch {
	case b >= '0' && b <= '9':
		return int(b - '0')
	case b >= 'a' && b <= 'f':
		return int(b-'a') + 10
	}
	return int(b-'A') + 10
}

// EncStr is the string hook of the object writers: PHP's
// filterText($this->ARC4($v), false, false) minus the filterText, i.e. just
// ARC4($v) when the document is encrypted and the value unchanged otherwise.
// The writers call it where Cpdf.php branches on $this->encrypted.
func (c *Cpdf) EncStr(id int, v string) string {
	e := c.encStateReadOnly()
	if e == nil || !e.encrypted {
		return v
	}
	c.EncryptInit(id)
	return string(c.ARC4([]byte(v)))
}

// EncryptOnly is ARC4($v) under the schedule already set (by a preceding
// EncryptInit($id) at the top of an object writer), for writers that encrypt
// several strings of one object with a single encryptInit.
func (c *Cpdf) EncryptOnly(v string) string {
	return string(c.ARC4([]byte(v)))
}

// EncData is the stream hook of the object writers: ARC4($tmp).
func (c *Cpdf) EncData(id int, data []byte) []byte {
	e := c.encStateReadOnly()
	if e == nil || !e.encrypted {
		return data
	}
	c.EncryptInit(id)
	return c.ARC4(data)
}

// EncFilter is filterText(ARC4($v), false, false) of the PHP writers.
func (c *Cpdf) EncFilter(id int, v string) string {
	return c.filterText(c.EncStr(id, v), false, false)
}

// encryptionObj is Cpdf's o_encryption object: the /Filter /Standard
// dictionary of an encrypted document. O and U arrive from the 'keys' step.
type encryptionObj struct {
	user, owner string
	p           int
	o, u        string
}

func (o *encryptionObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	b = append(b, "<<\n/Filter /Standard\n/V 1\n/R 2\n/O ("...)
	b = append(b, c.filterText(o.o, false, false)...)
	b = append(b, ")\n/U ("...)
	b = append(b, c.filterText(o.u, false, false)...)
	b = append(b, ")\n/P "...)
	// the two's-complement P value of o_encryption 'out'
	p := ((o.p ^ 255) + 1) * -1
	b = strconv.AppendInt(b, int64(p), 10)
	return append(b, "\n>>\nendobj"...)
}

// EncOutputKeys runs o_encryption's 'keys' step of Cpdf::output: the O and U
// values and the file key, computed once the file identifier exists.
func (c *Cpdf) EncOutputKeys() {
	e := c.encStateReadOnly()
	if e == nil || e.arc4ObjNum == 0 {
		return
	}
	obj := c.objects[e.arc4ObjNum].(*encryptionObj)

	pad := []byte{
		0x28, 0xBF, 0x4E, 0x5E, 0x4E, 0x75, 0x8A, 0x41,
		0x64, 0x00, 0x4E, 0x56, 0xFF, 0xFA, 0x01, 0x08,
		0x2E, 0x2E, 0x00, 0xB6, 0xD0, 0x68, 0x3E, 0x80,
		0x2F, 0x0C, 0xA9, 0xFE, 0x64, 0x53, 0x69, 0x7A,
	}

	// O: ARC4(padded user) under the padded owner's md5_16 key
	owner := padPassword(pad, []byte(obj.owner))
	tmp := c.Md516(owner)
	c.ARC4Init(tmp[:5])
	user := padPassword(pad, []byte(obj.user))
	obj.o = string(c.ARC4(user))

	// U: ARC4(pad) under the R2 file key, over the padded user
	u := append([]byte{}, user...)
	u = append(u, []byte(obj.o)...)
	u = append(u, byte(obj.p), 255, 255, 255)
	if id, ok := hexToBytes(c.FileIdentifier); ok {
		u = append(u, id...)
	}
	tmp = c.Md516(u)
	ukey := tmp[:5]
	c.ARC4Init(ukey)
	e.encryptionKey = append([]byte{}, ukey...)
	e.encrypted = true
	obj.u = string(c.ARC4(pad))
}

// padPassword pads or truncates a password to the 32 byte pad of 'keys'.
func padPassword(pad, pass []byte) []byte {
	out := append([]byte{}, pass...)
	if len(out) > 32 {
		return out[:32]
	}
	return append(out, pad[:32-len(out)]...)
}

// EncTrailerEntry is the /Encrypt line of the trailer (Cpdf::output).
func (c *Cpdf) EncTrailerEntry() string {
	e := c.encStateReadOnly()
	if e == nil || e.arc4ObjNum == 0 {
		return ""
	}
	return "/Encrypt " + strconv.Itoa(e.arc4ObjNum) + " 0 R\n"
}

// hexToBytes decodes a hex string (the file identifier).
func hexToBytes(s string) ([]byte, bool) {
	if len(s)%2 != 0 {
		return nil, false
	}
	out := make([]byte, len(s)/2)
	for i := 0; i < len(out); i++ {
		out[i] = byte(hexNibble(s[2*i])<<4 | hexNibble(s[2*i+1]))
	}
	return out, true
}

// ToUnicodeStream returns the ToUnicode CMap stream of o_toUnicode: the fixed
// stream, or the variant whose Registry/Ordering strings are
// filterText(ARC4(...)) when the document is encrypted.
func (c *Cpdf) ToUnicodeStream(id int) []byte {
	e := c.encStateReadOnly()
	if e == nil || !e.encrypted {
		return []byte(toUnicodeStream)
	}
	ord := c.EncFilter(id, "UCS")
	reg := c.EncFilter(id, "Adobe")
	return []byte(`/CIDInit /ProcSet findresource begin
12 dict begin
begincmap
/CIDSystemInfo
<</Registry (` + reg + `)
/Ordering (` + ord + `)
/Supplement 0
>> def
/CMapName /Adobe-Identity-UCS def
/CMapType 2 def
1 begincodespacerange
<0000> <FFFF>
endcodespacerange
1 beginbfrange
<0000> <FFFF> <0000>
endbfrange
endcmap
CMapName currentdict /CMap defineresource pop
end
end`)
}

// CIDSystemInfoBody is o_cidSystemInfo's out body: the registry and ordering
// strings, encrypted when the document is.
func (c *Cpdf) CIDSystemInfoBody(id int) []byte {
	e := c.encStateReadOnly()
	if e == nil || !e.encrypted {
		return []byte("<</Registry (Adobe)\n/Ordering (UCS)\n/Supplement 0\n>>\nendobj")
	}
	ord := c.EncFilter(id, "UCS")
	reg := c.EncFilter(id, "Adobe")
	return []byte("<</Registry (" + reg + ")\n/Ordering (" + ord + ")\n/Supplement 0\n>>\nendobj")
}
