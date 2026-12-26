package font

import (
	"crypto/md5"
	"encoding/hex"
	"os"
	"strings"
	"sync"
)

// FontStyle is the @font-face style array FontMetrics::registerFont takes: family, weight and style.
type FontStyle struct {
	Family string
	Weight string
	Style  string
}

// RegisterFont installs a font file for a family and variant, as FontMetrics::registerFont: it
// downloads the file (local path, data URI or remote URL), writes the font and its UFM metrics
// into the font directory under a deterministic name, and records the family. It reports whether
// the font was installed.
func (m *Metrics) RegisterFont(style FontStyle, remoteFile string) bool {
	fontname := mbStrToLower(style.Family)
	families := m.FontFamilies()

	entry := &variantMap{vals: map[string]string{}}
	if v, ok := families.get(fontname); ok {
		entry = v.clone()
	}

	styleString := m.Type(style.Weight + " " + style.Style)

	sum := md5.Sum([]byte(remoteFile))
	remoteHash := hex.EncodeToString(sum[:])

	prefix := fontname + "_" + styleString
	prefix = strings.Trim(prefix, "-")
	var ok bool
	prefix, ok = iconvTranslit(prefix)
	if !ok {
		prefix = "" // PHP: @iconv() returns false, and the string coercion that follows yields ""
	}
	// mb_detect_encoding/mb_convert_encoding are identity on the ASCII iconv output
	prefix = pregReplaceW(prefix)
	prefix = stripNonWord(prefix)

	localFile := prefix + "_" + remoteHash
	localFilePath := m.options.FontDir() + "/" + localFile

	if v, ok := entry.get(styleString); ok && localFilePath == v {
		return true
	}

	entry.set(styleString, localFile)

	// Download the remote file
	protocol := explodeURLProtocol(remoteFile)
	allowedProtocols := m.options.AllowedProtocols()
	rules, ok := allowedProtocols[protocol]
	if !ok {
		m.recordWarning("Permission denied on " + remoteFile + ". The communication protocol is not supported.")
		return false
	}

	for _, rule := range rules {
		result, message := rule(remoteFile)
		if result != true {
			m.recordWarning("Error loading " + remoteFile + ": " + message)
			return false
		}
	}

	remoteFileContent, ok := getFileContent(remoteFile, m.options.RootDir())
	if !ok {
		return false
	}

	localTempFile, err := os.CreateTemp(m.options.TempDir(), "dompdf-font-")
	if err != nil {
		return false
	}
	localTempFile.Close()
	os.WriteFile(localTempFile.Name(), remoteFileContent, 0o666)

	font, err := parseFontFile(remoteFileContent)
	if err != nil {
		os.Remove(localTempFile.Name())
		return false
	}
	os.WriteFile(localFilePath+".ufm", font.UFM(), 0o666)
	os.Remove(localTempFile.Name())

	if !fileExists(localFilePath + ".ufm") {
		return false
	}

	// As PHP's switch on Font::getFontType(): every type gets the .ttf extension
	fontExtension := ".ttf"

	os.WriteFile(localFilePath+fontExtension, remoteFileContent, 0o666)

	if !fileExists(localFilePath + fontExtension) {
		os.Remove(localFilePath + ".ufm")
		return false
	}

	m.SetFontFamily(fontname, entry)

	return true
}

var fileExistsCache sync.Map // path -> bool

func fileExists(p string) bool {
	if v, ok := fileExistsCache.Load(p); ok {
		return v.(bool)
	}
	_, err := os.Stat(p)
	fileExistsCache.Store(p, err == nil)
	return err == nil
}

// iconvTranslit is iconv('utf-8', 'us-ascii//TRANSLIT', $s): it approximates Latin letters and
// punctuation with ASCII, and fails (as iconv does) when a character has no approximation. The
// approximations follow libiconv's transliteration table; exotic scripts are not transliterated.
func iconvTranslit(s string) (string, bool) {
	var b strings.Builder
	for _, r := range s {
		if r < 0x80 {
			b.WriteRune(r)
			continue
		}
		t, ok := translit[r]
		if !ok {
			return "", false
		}
		b.WriteString(t)
	}
	return b.String(), true
}

// translit maps Latin letters and punctuation to their us-ascii//TRANSLIT approximations.
var translit = map[rune]string{
	'\u00a0': " ", '\u00a1': "!", '\u00a2': "c", '\u00a3': "PS", '\u00a4': "$?", '\u00a5': "Y",
	'\u00a6': "|", '\u00a7': "SS", '\u00a8': "\"", '\u00a9': "(C)", '\u00aa': "a", '\u00ab': "<<",
	'\u00ac': "!", '\u00ad': "-", '\u00ae': "(R)", '\u00af': "-",
	'\u00b0': "deg", '\u00b1': "+/-", '\u00b2': "2", '\u00b3': "3", '\u00b4': "'",
	'\u00b5': "u", '\u00b6': "P", '\u00b7': ".", '\u00b8': ",", '\u00b9': "1", '\u00ba': "o",
	'\u00bb': ">>", '\u00bc': " 1/4 ", '\u00bd': " 1/2 ", '\u00be': " 3/4 ", '\u00bf': "?",
	'\u00c0': "A", '\u00c1': "A", '\u00c2': "A", '\u00c3': "A", '\u00c4': "A", '\u00c5': "A",
	'\u00c6': "AE", '\u00c7': "C", '\u00c8': "E", '\u00c9': "E", '\u00ca': "E", '\u00cb': "E",
	'\u00cc': "I", '\u00cd': "I", '\u00ce': "I", '\u00cf': "I", '\u00d0': "D", '\u00d1': "N",
	'\u00d2': "O", '\u00d3': "O", '\u00d4': "O", '\u00d5': "O", '\u00d6': "O", '\u00d7': "x",
	'\u00d8': "O", '\u00d9': "U", '\u00da': "U", '\u00db': "U", '\u00dc': "U", '\u00dd': "Y",
	'\u00de': "Th", '\u00df': "ss",
	'\u00e0': "a", '\u00e1': "a", '\u00e2': "a", '\u00e3': "a", '\u00e4': "a", '\u00e5': "a",
	'\u00e6': "ae", '\u00e7': "c", '\u00e8': "e", '\u00e9': "e", '\u00ea': "e", '\u00eb': "e",
	'\u00ec': "i", '\u00ed': "i", '\u00ee': "i", '\u00ef': "i", '\u00f0': "d", '\u00f1': "n",
	'\u00f2': "o", '\u00f3': "o", '\u00f4': "o", '\u00f5': "o", '\u00f6': "o", '\u00f7': "/",
	'\u00f8': "o", '\u00f9': "u", '\u00fa': "u", '\u00fb': "u", '\u00fc': "u", '\u00fd': "y",
	'\u00fe': "th", '\u00ff': "y",
	'\u0100': "A", '\u0101': "a", '\u0102': "A", '\u0103': "a", '\u0104': "A", '\u0105': "a",
	'\u0106': "C", '\u0107': "c", '\u0108': "C", '\u0109': "c", '\u010a': "C", '\u010b': "c",
	'\u010c': "C", '\u010d': "c", '\u010e': "D", '\u010f': "d", '\u0110': "D", '\u0111': "d",
	'\u0112': "E", '\u0113': "e", '\u0114': "E", '\u0115': "e", '\u0116': "E", '\u0117': "e",
	'\u0118': "E", '\u0119': "e", '\u011a': "E", '\u011b': "e", '\u011c': "G", '\u011d': "g",
	'\u011e': "G", '\u011f': "g", '\u0120': "G", '\u0121': "g", '\u0122': "G", '\u0123': "g",
	'\u0124': "H", '\u0125': "h", '\u0126': "H", '\u0127': "h", '\u0128': "I", '\u0129': "i",
	'\u012a': "I", '\u012b': "i", '\u012c': "I", '\u012d': "i", '\u012e': "I", '\u012f': "i",
	'\u0130': "I", '\u0131': "i", '\u0132': "IJ", '\u0133': "ij", '\u0134': "J", '\u0135': "j",
	'\u0136': "K", '\u0137': "k", '\u0138': "k", '\u0139': "L", '\u013a': "l", '\u013b': "L",
	'\u013c': "l", '\u013d': "L", '\u013e': "l", '\u013f': "L", '\u0140': "l", '\u0141': "L",
	'\u0142': "l", '\u0143': "N", '\u0144': "n", '\u0145': "N", '\u0146': "n", '\u0147': "N",
	'\u0148': "n", '\u0149': "n", '\u014a': "NG", '\u014b': "ng", '\u014c': "O", '\u014d': "o",
	'\u014e': "O", '\u014f': "o", '\u0150': "O", '\u0151': "o", '\u0152': "OE", '\u0153': "oe",
	'\u0154': "R", '\u0155': "r", '\u0156': "R", '\u0157': "r", '\u0158': "R", '\u0159': "r",
	'\u015a': "S", '\u015b': "s", '\u015c': "S", '\u015d': "s", '\u015e': "S", '\u015f': "s",
	'\u0160': "S", '\u0161': "s", '\u0162': "T", '\u0163': "t", '\u0164': "T", '\u0165': "t",
	'\u0166': "T", '\u0167': "t", '\u0168': "U", '\u0169': "u", '\u016a': "U", '\u016b': "u",
	'\u016c': "U", '\u016d': "u", '\u016e': "U", '\u016f': "u", '\u0170': "U", '\u0171': "u",
	'\u0172': "U", '\u0173': "u", '\u0174': "W", '\u0175': "w", '\u0176': "Y", '\u0177': "y",
	'\u0178': "Y", '\u0179': "Z", '\u017a': "z", '\u017b': "Z", '\u017c': "z", '\u017d': "Z",
	'\u017e': "z", '\u017f': "s",
	'\u2010': "-", '\u2011': "-", '\u2012': "-", '\u2013': "-", '\u2014': "-", '\u2015': "-",
	'\u2018': "'", '\u2019': "'", '\u201a': ",", '\u201b': "'", '\u201c': "\"", '\u201d': "\"",
	'\u201e': "\"", '\u201f': "\"", '\u2020': "+", '\u2021': "++", '\u2022': "*", '\u2026': "...",
	'\u2030': "0/00", '\u2039': "<", '\u203a': ">", '\u203e': "-",
	'\u2122': "(TM)", '\u2190': "<-", '\u2192': "->", '\u2194': "<->",
}

// pregReplaceW is preg_replace("[\W]", "_", $s): every non-word byte becomes an underscore.
func pregReplaceW(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' {
			b.WriteByte(c)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// stripNonWord is preg_replace("/[^-_\w]+/", "", $s): drop runs that are not word characters,
// hyphens or underscores.
func stripNonWord(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-' {
			b.WriteByte(c)
		}
	}
	return b.String()
}
