package dompdf

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/onpaysb/dompdf-go/font"
)

// Options is dompdf's Options.php: the engine settings and their defaults. This port carries the
// options the font registry and the protocol rules need; the full option set is added in M16.
type Options struct {
	rootDir                 string
	tempDir                 string
	fontDir                 string
	fontCache               string
	chroot                  []string
	defaultFont             string
	fontHeightRatio         float64
	isFontSubsettingEnabled bool
	isRemoteEnabled         bool
	allowedRemoteHosts      []string
	allowedProtocols        map[string][]font.ProtocolRule
}

// NewOptions sets the Options::__construct defaults: the dompdf installation as root directory,
// its lib/fonts as font directory and cache, the system temp directory, "serif" as default font,
// font_height_ratio 1.1, font subsetting on, remote files off, and the data, file, http and https
// protocols with their validation rules. rootDir is the dompdf installation directory
// (the reference/vendor/dompdf/dompdf copy for the harness).
func NewOptions(rootDir string) *Options {
	o := &Options{
		rootDir:                 rootDir,
		defaultFont:             "serif",
		fontHeightRatio:         1.1,
		isFontSubsettingEnabled: true,
	}
	o.SetChroot([]string{rootDir})
	o.SetTempDir(os.TempDir())
	o.SetFontDir(rootDir + "/lib/fonts")
	o.SetFontCache(o.FontDir())
	o.AddAllowedProtocol("data://")
	o.AddAllowedProtocol("file://")
	o.AddAllowedProtocol("http://")
	o.AddAllowedProtocol("https://")
	return o
}

// SetAllowedProtocols sets the protocol whitelist, as Options::setAllowedProtocols: protocols
// without rules get their default rule (local file and phar validation, remote host validation).
func (o *Options) SetAllowedProtocols(protocols map[string][]font.ProtocolRule) {
	o.allowedProtocols = map[string][]font.ProtocolRule{}
	for protocol, rules := range protocols {
		o.AddAllowedProtocol(protocol, rules...)
	}
}

// AddAllowedProtocol adds a protocol to the whitelist, as Options::addAllowedProtocol.
func (o *Options) AddAllowedProtocol(protocol string, rules ...font.ProtocolRule) {
	if o.allowedProtocols == nil {
		o.allowedProtocols = map[string][]font.ProtocolRule{}
	}
	protocol = strings.ToLower(protocol)
	if len(rules) == 0 {
		switch protocol {
		case "data://":
		case "file://":
			rules = []font.ProtocolRule{o.ValidateLocalUri}
		case "http://", "https://":
			rules = []font.ProtocolRule{o.ValidateRemoteUri}
		case "phar://":
			rules = []font.ProtocolRule{o.ValidatePharUri}
		}
	}
	o.allowedProtocols[protocol] = rules
}

// AllowedProtocols returns the protocol whitelist with its rules, as Options::getAllowedProtocols.
func (o *Options) AllowedProtocols() map[string][]font.ProtocolRule { return o.allowedProtocols }

// RootDir returns the dompdf installation directory, as Options::getRootDir.
func (o *Options) RootDir() string { return o.rootDir }

// SetRootDir sets the dompdf installation directory, as Options::setRootDir.
func (o *Options) SetRootDir(dir string) {
	o.rootDir = dir
}

// TempDir returns the temporary directory, as Options::getTempDir.
func (o *Options) TempDir() string { return o.tempDir }

// SetTempDir sets the temporary directory, as Options::setTempDir.
func (o *Options) SetTempDir(dir string) { o.tempDir = dir }

// FontDir returns the user font directory, as Options::getFontDir.
func (o *Options) FontDir() string { return o.fontDir }

// SetFontDir sets the user font directory, as Options::setFontDir.
func (o *Options) SetFontDir(dir string) { o.fontDir = dir }

// FontCache returns the font metrics cache directory, as Options::getFontCache.
func (o *Options) FontCache() string { return o.fontCache }

// SetFontCache sets the font metrics cache directory, as Options::setFontCache.
func (o *Options) SetFontCache(dir string) { o.fontCache = dir }

// Chroot returns the local file whitelist directories, as Options::getChroot.
func (o *Options) Chroot() []string { return o.chroot }

// SetChroot sets the local file whitelist directories, as Options::setChroot.
func (o *Options) SetChroot(chroot []string) {
	o.chroot = append([]string(nil), chroot...)
}

// DefaultFont returns the default font family, as Options::getDefaultFont.
func (o *Options) DefaultFont() string { return o.defaultFont }

// SetDefaultFont sets the default font family, as Options::setDefaultFont: empty resets to "serif".
func (o *Options) SetDefaultFont(font string) {
	if s := strings.Trim(font, " \t\n\r\x00\x0B"); font != "" && s != "" {
		o.defaultFont = font
	} else {
		o.defaultFont = "serif"
	}
}

// FontHeightRatio returns the font height ratio, as Options::getFontHeightRatio.
func (o *Options) FontHeightRatio() float64 { return o.fontHeightRatio }

// SetFontHeightRatio sets the font height ratio, as Options::setFontHeightRatio.
func (o *Options) SetFontHeightRatio(ratio float64) { o.fontHeightRatio = ratio }

// IsFontSubsettingEnabled reports whether font subsetting is on, as Options::getIsFontSubsettingEnabled.
func (o *Options) IsFontSubsettingEnabled() bool { return o.isFontSubsettingEnabled }

// SetIsFontSubsettingEnabled turns font subsetting on or off, as Options::setIsFontSubsettingEnabled.
func (o *Options) SetIsFontSubsettingEnabled(enabled bool) { o.isFontSubsettingEnabled = enabled }

// IsRemoteEnabled reports whether remote files may be loaded, as Options::isRemoteEnabled.
func (o *Options) IsRemoteEnabled() bool { return o.isRemoteEnabled }

// SetIsRemoteEnabled turns remote file loading on or off, as Options::setIsRemoteEnabled.
func (o *Options) SetIsRemoteEnabled(enabled bool) { o.isRemoteEnabled = enabled }

// AllowedRemoteHosts returns the remote host whitelist, as Options::getAllowedRemoteHosts.
func (o *Options) AllowedRemoteHosts() []string { return o.allowedRemoteHosts }

// SetAllowedRemoteHosts sets the remote host whitelist, as Options::setAllowedRemoteHosts.
func (o *Options) SetAllowedRemoteHosts(hosts []string) {
	if hosts == nil {
		o.allowedRemoteHosts = nil
		return
	}
	out := make([]string, 0, len(hosts))
	for _, host := range hosts {
		out = append(out, strings.ToLower(strings.TrimSpace(host)))
	}
	o.allowedRemoteHosts = out
}

// ValidateLocalUri checks a local URI against the chroot whitelist, as Options::validateLocalUri.
func (o *Options) ValidateLocalUri(uri string) (bool, string) {
	if uri == "" {
		return false, "The URI must not be empty."
	}

	realfile := realpath(strings.ReplaceAll(uri, "file://", ""))
	if realfile == "" {
		return false, "File not found."
	}

	dirs := append(append([]string(nil), o.chroot...), o.rootDir)
	for _, chrootPath := range dirs {
		chrootPath = realpath(chrootPath)
		if chrootPath == "" {
			continue
		}

		normalizedChrootPath := strings.TrimRight(chrootPath, string(os.PathSeparator)) + string(os.PathSeparator)
		if realfile == chrootPath || strings.HasPrefix(realfile, normalizedChrootPath) {
			return true, ""
		}
	}
	return false, "Permission denied. The file could not be found under the paths specified by Options::chroot."
}

// ValidatePharUri checks a phar URI, as Options::validatePharUri. phar is out of scope.
func (o *Options) ValidatePharUri(uri string) (bool, string) {
	if uri == "" {
		return false, "The URI must not be empty."
	}
	file := ""
	if i := strings.Index(uri, ".phar"); i >= 0 {
		file = uri[:i+5]
		if len(file) > 7 {
			file = file[7:]
		} else {
			file = ""
		}
	}
	return o.ValidateLocalUri(file)
}

// ValidateRemoteUri checks a remote URI, as Options::validateRemoteUri.
func (o *Options) ValidateRemoteUri(uri string) (bool, string) {
	if uri == "" {
		return false, "The URI must not be empty."
	}

	if !o.isRemoteEnabled {
		return false, "Remote file requested, but remote file download is disabled."
	}

	if len(o.allowedRemoteHosts) > 0 {
		host := ""
		if i := strings.Index(uri, "://"); i >= 0 {
			rest := uri[i+3:]
			if j := strings.IndexAny(rest, "/?#"); j >= 0 {
				rest = rest[:j]
			}
			if k := strings.LastIndexByte(rest, '@'); k >= 0 {
				rest = rest[k+1:]
			}
			if k := strings.LastIndexByte(rest, ':'); k >= 0 {
				rest = rest[:k]
			}
			host = strings.ToLower(rest)
		}

		allowed := false
		for _, h := range o.allowedRemoteHosts {
			if h == host {
				allowed = true
				break
			}
		}
		if !allowed {
			return false, "Remote host is not in allowed list: " + host
		}
	}

	return true, ""
}

// realpath is PHP's realpath: the absolute, symlink-resolved path, or "" when it does not exist.
func realpath(p string) string {
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return ""
	}
	return resolved
}

// ImageByteSizeLimitNum is the image byte size limit as a number. The option
// arrives with M16; until then there is no limit.
func (o *Options) ImageByteSizeLimitNum() float64 { return -1 }
