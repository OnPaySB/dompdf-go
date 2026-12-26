package pdf

import (
	"bytes"
	"compress/zlib"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"strconv"
	"time"
)

// Version is the PDF version Cpdf writes.
const Version = "1.7"

// Color is a fill or stroke colour: RGB when N is 3, CMYK when N is 4. Components are 0 to 1.
type Color struct {
	V [4]float64
	N int

	// Str is set when PHP passed a string instead of an array (dompdf does with "transparent"): Cpdf then reads
	// its characters as components, so "transparent" is CMYK 0 0 0 0, equal only to the same string.
	Str string
}

// StringColor is the colour Cpdf makes of a string passed as a colour array.
func StringColor(s string) Color {
	c := Color{Str: s, N: 3}
	if len(s) >= 4 {
		c.N = 4
	}
	for i := 0; i < c.N && i < len(s); i++ {
		c.V[i] = phpFloatval(s[i : i+1])
	}
	return c
}

// RGB returns an RGB colour.
func RGB(r, g, b float64) Color { return Color{V: [4]float64{r, g, b}, N: 3} }

type transparency struct {
	mode    string
	opacity float64
}

type stateEntry struct {
	col, str *Color
	lin      string
}

type stackEntry struct {
	c, p int
}

type looseEntry struct {
	id     int
	target string
}

type imageEntry struct {
	label string
	w, h  int
	c     int
}

// Cpdf is a port of dompdf's lib/Cpdf.php: a stateful PDF writer. Objects are numbered and written in the same
// order and format as the PHP class, so a document built with the same calls is the same byte for byte (apart
// from the Flate streams, whose compressed bytes depend on the zlib implementation).
type Cpdf struct {
	encryption *encState // nil until the document is encrypted or has a form

	numObj  int
	objects []object // indexed by object ID, nil for unused IDs

	catalogID           int
	indirectReferenceID int
	infoObject          int
	procsetObjectID     int
	firstPageID         int

	// DefaultFont is selected when text is drawn before any font was selected.
	DefaultFont string

	fonts           map[string]*Font
	currentFont     string
	currentBaseFont string
	currentFontNum  int
	numFonts        int
	stringSubsets   map[string][]int

	currentNode     int
	currentPage     int
	currentContents int
	contents        *contentsObj // objects[currentContents]

	numStates int
	gstates   []gstate // index is the state number, 0 unused

	currentColor       *Color
	currentStrokeColor *Color
	fillRule           string
	currentLineStyle   string
	currentLineTrans   *transparency
	currentFillTrans   *transparency

	stateStack  map[int]stateEntry
	nStateStack int
	numPages    int
	stack       map[int]stackEntry
	nStack      int

	looseObjects    map[int]bool
	addLooseObjects []looseEntry

	numImages      int
	imagelist      map[string]imageEntry
	imageAlphaList map[string][2]string
	tempImages     int               // temp image names given out
	formLabels     map[string]string // form XObjects by key
	dicts          map[string]int    // object IDs of shared dictionaries

	compression     bool
	isUnicode       bool
	fontcache       string
	tmp             string
	javascript      string
	destinations    map[string]int
	currentPageSize [2]float64

	// FileIdentifier is the /ID written in the trailer. Output generates one when it's empty.
	FileIdentifier string

	// Messages collects debugging messages, as Cpdf::$messages.
	Messages []byte
}

// New starts a document whose first page has the given media box, as `new Cpdf($pageSize, $isUnicode,
// $fontcache, $tmp)`.
func New(pageSize [4]float64, isUnicode bool, fontcache, tmp string) *Cpdf {
	c := &Cpdf{
		fonts:            map[string]*Font{},
		stringSubsets:    map[string][]int{},
		fillRule:         "nonzero",
		currentLineTrans: &transparency{"Normal", 1},
		currentFillTrans: &transparency{"Normal", 1},
		stateStack:       map[int]stateEntry{},
		stack:            map[int]stackEntry{},
		looseObjects:     map[int]bool{},
		imagelist:        map[string]imageEntry{},
		imageAlphaList:   map[string][2]string{},
		compression:      true,
		isUnicode:        isUnicode,
		fontcache:        trimRightSlashes(fontcache),
		tmp:              tmp,
		destinations:     map[string]int{},
	}
	c.DefaultFont = filepath.ToSlash(filepath.Join(DompdfFontDir, "Helvetica.afm"))
	c.newDocument(pageSize)
	return c
}

// DompdfFontDir is dompdf's lib/fonts directory, home of the core font metrics.
var DompdfFontDir = "lib/fonts"

func trimRightSlashes(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '/' || s[len(s)-1] == '\\') {
		s = s[:len(s)-1]
	}
	return s
}

func (c *Cpdf) setObject(id int, o object) {
	for len(c.objects) <= id {
		c.objects = append(c.objects, nil)
	}
	c.objects[id] = o
}

func (c *Cpdf) newDocument(pageSize [4]float64) {
	c.numObj = 0
	c.objects = nil

	c.numObj++
	c.oCatalogNew(c.numObj)

	c.numObj++
	c.oOutlinesNew(c.numObj)

	c.numObj++
	c.oPagesNew(c.numObj)
	c.pagesObj(c.numObj).setMediaBox(c, pageSize)
	c.currentNode = 3

	c.numObj++
	c.oProcsetNew(c.numObj)

	c.numObj++
	c.oInfoNew(c.numObj)

	c.numObj++
	c.oPageNew(c.numObj)

	c.firstPageID = c.currentContents
}

// FirstPageID returns the contents object of the first page.
func (c *Cpdf) FirstPageID() int { return c.firstPageID }

// NumObj returns the highest object ID allocated so far.
func (c *Cpdf) NumObj() int { return c.numObj }

func (c *Cpdf) addMessage(msg string) {
	c.Messages = append(c.Messages, msg...)
	c.Messages = append(c.Messages, '\n')
}

func (c *Cpdf) addContent(s string) {
	c.contents.c = append(c.contents.c, s...)
}

// gzcompress compresses like PHP's gzcompress($data, 6): a zlib stream.
func gzcompress(data []byte) []byte {
	var b bytes.Buffer
	b.Grow(len(data)/2 + 64)
	w, _ := zlib.NewWriterLevel(&b, 6)
	w.Write(data)
	w.Close()
	return b.Bytes()
}

// Output returns the PDF document. With debug set the streams are not compressed, as Cpdf::output(true).
func (c *Cpdf) Output(debug bool) []byte {
	if debug {
		c.compression = false
	}

	if c.javascript != "" {
		c.numObj++
		jsID := c.numObj
		c.setObject(jsID, &embedjsObj{names: "[(EmbeddedJS) " + strconv.Itoa(jsID+1) + " 0 R]"})
		c.numObj++
		c.setObject(c.numObj, &javascriptObj{js: "(" + c.filterText(c.javascript, true, false) + ")"})
		c.indirectReferencesAdd("JavaScript", jsID)
	}

	if c.FileIdentifier == "" {
		info := c.objects[c.infoObject].(*infoObj)
		var tmp []byte
		for _, kv := range info.entries {
			tmp = append(tmp, kv.v...)
		}
		sum := md5.Sum(fmt.Appendf(nil, "DOMPDF%s%d%d", tmp, time.Now().UnixNano(), rand.Int64()))
		c.FileIdentifier = hex.EncodeToString(sum[:])
	}
	c.EncOutputKeys() // o_encryption 'keys' once the file identifier exists

	n := len(c.objects)
	for id := 0; id < n; id++ {
		if f, ok := c.objects[id].(*fontObj); ok {
			c.oFontAdd(id, f)
		}
	}

	var out bytes.Buffer
	out.WriteString("%PDF-" + Version)
	xref := make([]int, 0, len(c.objects))
	pos := out.Len()
	// Objects created while writing (only fonts selected for an info string) are left out, as PHP's foreach
	// works on a copy of the array
	n = len(c.objects)
	buf := make([]byte, 0, 4096)
	for id := 0; id < n; id++ {
		o := c.objects[id]
		if o == nil {
			continue
		}
		buf = o.out(c, id, buf[:0])
		out.Write(buf)
		xref = append(xref, pos+1)
		pos += len(buf)
	}

	fmt.Fprintf(&out, "\nxref\n0 %d\n0000000000 65535 f \n", len(xref)+1)
	for _, p := range xref {
		fmt.Fprintf(&out, "%010d 00000 n \n", p)
	}
	fmt.Fprintf(&out, "trailer\n<<\n/Size %d\n/Root 1 0 R\n/Info %d 0 R\n", len(xref)+1, c.infoObject)
	out.WriteString(c.EncTrailerEntry())
	fmt.Fprintf(&out, "/ID[<%s><%s>]\n", c.FileIdentifier, c.FileIdentifier)
	pos++
	fmt.Fprintf(&out, ">>\nstartxref\n%d\n%%%%EOF\n", pos)
	return out.Bytes()
}
