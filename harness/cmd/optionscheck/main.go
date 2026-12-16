// Command optionscheck compares the Go options (dompdf.Options) with
// dompdf's Options: it dumps both through reference/options.php and its own Go
// run and diffs the lines. It covers the M16 done condition (the options matrix
// fixtures): every option's default value and the effect of its setter, the
// set()/get() attribute mapping with the enable* aliases, the setImageByteSizeLimit
// quirks, the artifact path validation, the validate* rules, and isPhpEnabled
// being rejected (PLAN.md's out-of-scope note).
//
//	go run ./harness/cmd/optionscheck
package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"

	"github.com/onpaysb/dompdf-go/dompdf"
	"github.com/onpaysb/dompdf-go/font"
	"github.com/onpaysb/dompdf-go/harness/fixtures"
)

// userAgent matches the httpContext user agent value in a dump line.
var userAgent = regexp.MustCompile(`(user_agent: string )[^}]*`)

// names lists the options in Options.php's declaration order.
var names = []string{
	"rootDir", "tempDir", "fontDir", "fontCache", "chroot", "allowedProtocols",
	"artifactPathValidation", "logOutputFile", "defaultMediaType", "defaultPaperSize",
	"defaultPaperOrientation", "defaultFont", "dpi", "fontHeightRatio", "imageByteSizeLimit",
	"isPhpEnabled", "isRemoteEnabled", "allowedRemoteHosts", "isPdfAEnabled",
	"isJavascriptEnabled", "isHtml5ParserEnabled", "isFontSubsettingEnabled",
	"debugPng", "debugKeepTemp", "debugCss", "debugLayout", "debugLayoutLines",
	"debugLayoutBlocks", "debugLayoutInline", "debugLayoutPaddingBox",
	"pdfBackend", "pdflibLicense", "httpContext",
}

func main() {
	root := fixtures.Root()
	rootDir := phpRealpath(filepath.Join(root, "reference", "vendor", "dompdf", "dompdf"))
	memLimit := "1G"
	for _, arg := range fixtures.PHPArgs {
		if strings.HasPrefix(arg, "memory_limit=") {
			memLimit = strings.TrimPrefix(arg, "memory_limit=")
		}
	}

	// The user agent names dompdf-go and its version instead of dompdf's, by design
	want := userAgent.ReplaceAllString(runPHP(root, rootDir), "${1}<user agent>")
	got := userAgent.ReplaceAllString(goDump(rootDir, memLimit), "${1}<user agent>")

	wl, gl := strings.Split(want, "\n"), strings.Split(got, "\n")
	ok, failed, diffs := 0, 0, 0
	for i := 0; i < len(wl) || i < len(gl); i++ {
		var a, b string
		if i < len(wl) {
			a = wl[i]
		}
		if i < len(gl) {
			b = gl[i]
		}
		if a == b {
			if a != "" {
				ok++
			}
			continue
		}
		failed++
		if diffs < 15 {
			fmt.Printf("line %d:\n    PHP: %.240q\n    Go:  %.240q\n", i+1, a, b)
			diffs++
		}
	}
	fmt.Printf("%d lines equal, %d differ\n", ok, failed)
	if failed > 0 {
		os.Exit(1)
	}
}

// phpRealpath is PHP's realpath on this platform: the absolute path with its
// on-disk case (which differs from the working directory's typed case on
// Windows), so both sides dump the same rootDir strings.
func phpRealpath(p string) string {
	args := append(append([]string{}, fixtures.PHPArgs...), "-r", "echo realpath($argv[1]);", p)
	out, err := exec.Command("php", args...).Output()
	if err != nil {
		panic(err)
	}
	s := strings.TrimSpace(string(out))
	if s == "" {
		return p
	}
	return s
}

func runPHP(root, rootDir string) string {
	args := append(append([]string{}, fixtures.PHPArgs...), filepath.Join(root, "reference", "options.php"), rootDir)
	cmd := exec.Command("php", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "php options.php failed: %v\n%s\n", err, stderr.String())
		os.Exit(1)
	}
	return string(out)
}

// esc escapes a dump field as reference/options.php does.
func esc(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\t", "\\t")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return strings.ReplaceAll(s, "\r", "\\r")
}

func line(w *strings.Builder, fields ...string) {
	for i, f := range fields {
		if i > 0 {
			w.WriteByte('\t')
		}
		w.WriteString(esc(f))
	}
	w.WriteByte('\n')
}

// fmtv formats a value as reference/options.php's fmtv does.
func fmtv(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		if x {
			return "bool true"
		}
		return "bool false"
	case int:
		return fmt.Sprintf("int %d", x)
	case int64:
		return fmt.Sprintf("int %d", x)
	case float64:
		return "float " + fmtfloat(x)
	case string:
		return "string " + esc(x)
	case []string:
		if x == nil {
			return "null"
		}
		parts := make([]string, 0, len(x))
		for _, item := range x {
			parts = append(parts, fmtv(item))
		}
		return "array [" + strings.Join(parts, ", ") + "]"
	case []any:
		parts := make([]string, 0, len(x))
		for _, item := range x {
			parts = append(parts, fmtv(item))
		}
		return "array [" + strings.Join(parts, ", ") + "]"
	case []float64:
		parts := make([]string, 0, len(x))
		for _, item := range x {
			parts = append(parts, fmtv(item))
		}
		return "array [" + strings.Join(parts, ", ") + "]"
	case [2]any:
		return "array [" + fmtv(x[0]) + ", " + fmtv(x[1]) + "]"
	case map[string][]font.ProtocolRule:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sortStrings(keys)
		parts := make([]string, 0, len(x))
		for _, k := range keys {
			rules := make([]string, 0, len(x[k]))
			for _, r := range x[k] {
				rules = append(rules, ruleName(r))
			}
			parts = append(parts, esc(k)+": map {rules: array ["+strings.Join(rules, ", ")+"]}")
		}
		return "map {" + strings.Join(parts, ", ") + "}"
	case dompdf.HttpContext:
		m := make(map[string]any, len(x))
		for k, v := range x {
			m[k] = map[string]any(v)
		}
		return fmtMap(m)
	case map[string]any:
		return fmtMap(x)
	case dompdf.ArtifactPathValidation:
		if x == nil {
			return "null"
		}
		if reflect.ValueOf(x).Pointer() == reflect.ValueOf(new(dompdf.Options).ValidateArtifactPath).Pointer() {
			return "callable validateArtifactPath"
		}
		return "callable custom"
	case font.ProtocolRule:
		return ruleName(x)
	}
	return "?"
}

func fmtMap(m map[string]any) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sortStrings(keys)
	parts := make([]string, 0, len(m))
	for _, k := range keys {
		parts = append(parts, esc(k)+": "+fmtv(m[k]))
	}
	return "map {" + strings.Join(parts, ", ") + "}"
}

// ruleName names a protocol rule by its method, as PHP's [obj, "method"]
// callables print.
func ruleName(r font.ProtocolRule) string {
	p := reflect.ValueOf(r).Pointer()
	o := &dompdf.Options{}
	for _, c := range []struct {
		name string
		fn   font.ProtocolRule
	}{
		{"validateLocalUri", o.ValidateLocalUri},
		{"validateRemoteUri", o.ValidateRemoteUri},
		{"validatePharUri", o.ValidatePharUri},
	} {
		if reflect.ValueOf(c.fn).Pointer() == p {
			return "callable " + c.name
		}
	}
	return "callable custom"
}

// fmtfloat formats a float as PHP's var_export does.
func fmtfloat(f float64) string {
	s := fmt.Sprintf("%v", f)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// goDump mirrors reference/options.php line for line on the Go side.
func goDump(rootDir, memLimit string) string {
	var w strings.Builder

	// Defaults, in declaration order
	o := dompdf.NewOptions(rootDir)
	o.SetImageByteSizeLimit(memLimit)
	for _, name := range names {
		line(&w, "default", name, fmtv(o.Get(name)))
	}
	line(&w, "default", "memoryLimit", fmtv(memLimit))

	// One case per setter behaviour: a fresh Options, the calls, the full state
	cases := []struct {
		id string
		fn func(o *dompdf.Options)
	}{
		{"root_dir", func(o *dompdf.Options) { o.SetRootDir("D:/alt/root") }},
		{"root_dir_phar", func(o *dompdf.Options) { o.SetRootDir("phar://x") }},
		{"temp_dir", func(o *dompdf.Options) { o.SetTempDir("D:/alt/tmp") }},
		{"temp_dir_phar", func(o *dompdf.Options) { o.SetTempDir("phar://tmp") }},
		{"font_dir_phar", func(o *dompdf.Options) { o.SetFontDir("phar://fonts") }},
		{"font_cache_phar", func(o *dompdf.Options) { o.SetFontCache("phar://cache") }},
		{"log_output_file", func(o *dompdf.Options) { o.SetLogOutputFile("D:/logs/x.log") }},
		{"log_output_phar", func(o *dompdf.Options) { o.SetLogOutputFile("phar://log") }},
		{"chroot_array", func(o *dompdf.Options) { o.SetChroot([]string{"/a", "/b"}) }},
		{"chroot_string", func(o *dompdf.Options) { o.SetValue("chroot", "/a,/b") }},
		{"chroot_empty_string", func(o *dompdf.Options) { o.SetValue("chroot", "") }},
		{"default_font", func(o *dompdf.Options) { o.SetDefaultFont("helvetica") }},
		{"default_font_empty", func(o *dompdf.Options) { o.SetDefaultFont("") }},
		{"default_font_spaces", func(o *dompdf.Options) { o.SetDefaultFont("  ") }},
		{"default_font_keeps", func(o *dompdf.Options) { o.SetDefaultFont(" serif ") }},
		{"default_media_type", func(o *dompdf.Options) { o.SetDefaultMediaType("print") }},
		{"paper_size_string", func(o *dompdf.Options) { o.SetDefaultPaperSize("a4") }},
		{"paper_size_array", func(o *dompdf.Options) { o.SetDefaultPaperSize([]any{595.28, 841.89}) }},
		{"paper_orientation", func(o *dompdf.Options) { o.SetDefaultPaperOrientation("landscape") }},
		{"dpi", func(o *dompdf.Options) { o.SetDpi(72) }},
		{"font_height_ratio", func(o *dompdf.Options) { o.SetFontHeightRatio(1.3) }},
		{"limit_128M", func(o *dompdf.Options) { o.SetImageByteSizeLimit("128M") }},
		{"limit_512K", func(o *dompdf.Options) { o.SetImageByteSizeLimit("512K") }},
		{"limit_2G", func(o *dompdf.Options) { o.SetImageByteSizeLimit("2G") }},
		{"limit_128m", func(o *dompdf.Options) { o.SetImageByteSizeLimit("128m") }},
		{"limit_12.5M", func(o *dompdf.Options) { o.SetImageByteSizeLimit("12.5M") }},
		{"limit_abc", func(o *dompdf.Options) { o.SetImageByteSizeLimit("abc") }},
		{"limit_0", func(o *dompdf.Options) { o.SetImageByteSizeLimit("0") }},
		{"limit_neg", func(o *dompdf.Options) { o.SetImageByteSizeLimit("-1") }},
		{"limit_5.0", func(o *dompdf.Options) { o.SetImageByteSizeLimit("5.0") }},
		{"limit_1e3", func(o *dompdf.Options) { o.SetImageByteSizeLimit("1e3") }},
		{"limit_space5", func(o *dompdf.Options) { o.SetImageByteSizeLimit(" 5") }},
		{"limit_hex", func(o *dompdf.Options) { o.SetImageByteSizeLimit("0x10") }},
		{"limit_int", func(o *dompdf.Options) { o.SetImageByteSizeLimit(1234) }},
		{"limit_float", func(o *dompdf.Options) { o.SetImageByteSizeLimit(5.0) }},
		{"limit_null", func(o *dompdf.Options) { o.SetImageByteSizeLimit(nil) }},
		{"limit_string_after", func(o *dompdf.Options) {
			o.SetImageByteSizeLimit("5.0")
			o.SetImageByteSizeLimit("0x10")
		}},
		{"subsetting_off", func(o *dompdf.Options) { o.SetIsFontSubsettingEnabled(false) }},
		{"html5_parser_off", func(o *dompdf.Options) { o.SetIsHtml5ParserEnabled(false) }},
		{"javascript_off", func(o *dompdf.Options) { o.SetIsJavascriptEnabled(false) }},
		{"remote_on", func(o *dompdf.Options) { o.SetIsRemoteEnabled(true) }},
		{"hosts_null", func(o *dompdf.Options) {
			o.SetIsRemoteEnabled(true)
			o.SetAllowedRemoteHosts([]string{"Example.COM", "X.Y"})
			o.SetAllowedRemoteHosts(nil)
		}},
		{"hosts_list", func(o *dompdf.Options) { o.SetAllowedRemoteHosts([]string{"Example.COM", "X.Y"}) }},
		{"hosts_empty", func(o *dompdf.Options) { o.SetAllowedRemoteHosts([]string{}) }},
		{"pdfa_on", func(o *dompdf.Options) { o.SetIsPdfAEnabled(true) }},
		{"debug_all_off", func(o *dompdf.Options) {
			o.SetDebugPng(true)
			o.SetDebugKeepTemp(true)
			o.SetDebugCss(true)
			o.SetDebugPng(false)
			o.SetDebugKeepTemp(false)
			o.SetDebugCss(false)
			o.SetDebugLayout(false)
			o.SetDebugLayoutLines(false)
			o.SetDebugLayoutBlocks(false)
			o.SetDebugLayoutInline(false)
			o.SetDebugLayoutPaddingBox(false)
		}},
		{"debug_layout_boxes", func(o *dompdf.Options) {
			o.SetDebugLayout(true)
			o.SetDebugLayoutLines(false)
		}},
		{"pdf_backend", func(o *dompdf.Options) { o.SetPdfBackend("GD") }},
		{"pdflib_license", func(o *dompdf.Options) { o.SetPdflibLicense("key") }},
		{"http_context", func(o *dompdf.Options) {
			o.SetHttpContext(dompdf.HttpContext{"http": map[string]any{"follow_location": true, "timeout": 5}})
		}},
		{"protocols_list", func(o *dompdf.Options) {
			o.SetValue("allowedProtocols", []any{"data://", "file://"})
		}},
		{"protocols_map", func(o *dompdf.Options) {
			o.SetValue("allowedProtocols", map[string]any{
				"phar://": map[string]any{"rules": []any{}},
				"ftp://":  []any{},
				"file://": "",
			})
		}},
		{"protocols_rules", func(o *dompdf.Options) {
			o.SetValue("allowedProtocols", map[string]any{
				"file://": map[string]any{"rules": []any{font.ProtocolRule(o.ValidateLocalUri), font.ProtocolRule(o.ValidatePharUri)}},
			})
		}},
		{"protocols_add_phar", func(o *dompdf.Options) { o.AddAllowedProtocol("phar://") }},
		{"artifact_null", func(o *dompdf.Options) {
			o.SetArtifactPathValidation(nil)
			o.SetFontDir("phar://fonts")
		}},
		{"artifact_custom", func(o *dompdf.Options) {
			o.SetArtifactPathValidation(func(path, option string) bool { return option != "fontCache" })
			o.SetFontDir("D:/fonts")
			o.SetFontCache("D:/cache")
		}},
		{"artifact_custom_strict", func(o *dompdf.Options) {
			o.SetArtifactPathValidation(func(path, option string) bool { return true })
			o.SetFontDir("D:/fonts")
		}},
		{"set_snake", func(o *dompdf.Options) {
			o.SetValue("default_font", "helvetica")
			o.SetValue("dpi", 72)
		}},
		{"set_camel", func(o *dompdf.Options) { o.SetValue("defaultFont", "arial") }},
		{"set_upper", func(o *dompdf.Options) { o.SetValue("DEFAULT_FONT", "x") }},
		{"set_spaces", func(o *dompdf.Options) { o.SetValue("default font", "arial") }},
		{"set_image_memory_limit", func(o *dompdf.Options) { o.SetValue("image_memory_limit", "1M") }},
		{"set_enable_remote", func(o *dompdf.Options) { o.SetValue("enable_remote", true) }},
		{"set_enable_javascript", func(o *dompdf.Options) { o.SetValue("enable_javascript", false) }},
		{"set_enable_html5_parser", func(o *dompdf.Options) { o.SetValue("enable_html5_parser", false) }},
		{"set_enable_font_subsetting", func(o *dompdf.Options) { o.SetValue("enable_font_subsetting", false) }},
		{"set_enable_pdfa_lower", func(o *dompdf.Options) { o.SetValue("enable_pdfa", true) }},
		{"set_enablePdfA", func(o *dompdf.Options) { o.SetValue("enablePdfA", true) }},
		{"set_unknown", func(o *dompdf.Options) { o.SetValue("foo_bar", 1) }},
		{"set_allowed_protocols", func(o *dompdf.Options) {
			o.SetValue("allowed_protocols", map[string]any{"ftp://": map[string]any{"rules": []any{}}})
		}},
		{"set_chroot_string", func(o *dompdf.Options) { o.SetValue("chroot", "/a,/b") }},
		{"set_paper_array", func(o *dompdf.Options) {
			o.SetValue("default_paper_size", []any{595.28, 841.89})
			o.SetValue("default_paper_orientation", "landscape")
		}},
	}
	for _, c := range cases {
		o := fresh(rootDir, memLimit)
		c.fn(o)
		line(&w, "case", c.id)
		for _, name := range names {
			line(&w, "get", "case", c.id, name, fmtv(o.Get(name)))
		}
	}

	// isPhpEnabled is rejected: the contract the matrix encodes for both sides
	for _, c := range []struct {
		id    string
		key   string
		value any
	}{
		{"set_is_php_enabled", "is_php_enabled", true},
		{"set_isPhpEnabled", "isPhpEnabled", true},
		{"set_enable_php", "enable_php", true},
		{"set_is_php_enabled_false", "isPhpEnabled", false},
	} {
		o := fresh(rootDir, memLimit)
		result := "accepted"
		if err := o.SetValue(c.key, c.value); err != nil {
			result = "rejected"
		}
		line(&w, "case", c.id, result)
	}

	// get() on fresh options: the key mapping and its aliases
	o = fresh(rootDir, memLimit)
	o.SetValue("default_font", "helvetica")
	o.SetValue("dpi", 72)
	o.SetValue("enable_remote", true)
	for _, key := range []string{
		"default_font", "defaultFont", "DEFAULT_FONT", "default font", "dpi", "enable_remote",
		"enable_php", "enablePdfA", "enable_pdfa", "image_memory_limit", "image_byte_size_limit",
		"foo", "chroot", "get_chroot", "rootDir", "debug_layout_lines", "httpContext",
	} {
		line(&w, "map", key, fmtv(o.Get(key)))
	}
	line(&w, "map", "two_arg_set", "skipped")

	// the validate* rules
	o = fresh(rootDir, memLimit)
	for _, uri := range []string{"", "/tmp/x", "phar://x.phar/y", "PHAR://a", "http://user@:80", ":", "C:/temp/x", "ftp://x", "notaurl", "a://", "//x", "http://a:99999/x"} {
		ok := o.ValidateArtifactPath(uri, "x")
		line(&w, "validate", "validateArtifactPath", uri, fmtv(ok))
	}
	existing := rootDir + "/lib/fonts/DejaVuSans.ttf"
	missing := rootDir + "/lib/fonts/missing.ttf"
	outside := filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(rootDir))), "composer.json")
	for _, uri := range []string{"", "file://" + existing, existing, missing, outside} {
		ok, msg := o.ValidateLocalUri(uri)
		line(&w, "validate", "validateLocalUri", uri, fmtv([2]any{ok, nullable(msg)}))
	}
	for _, uri := range []string{"phar://a.phar/b", "noext", "xx.phar", "abcdefghij"} {
		ok, msg := o.ValidatePharUri(uri)
		line(&w, "validate", "validatePharUri", uri, fmtv([2]any{ok, nullable(msg)}))
	}
	for _, uri := range []string{"http://x/", "notaurl"} {
		ok, msg := o.ValidateRemoteUri(uri)
		line(&w, "validate", "validateRemoteUri_disabled", uri, fmtv([2]any{ok, nullable(msg)}))
	}
	o.SetIsRemoteEnabled(true)
	for _, uri := range []string{"http://x/", "notaurl", "//example.com/x"} {
		ok, msg := o.ValidateRemoteUri(uri)
		line(&w, "validate", "validateRemoteUri_open", uri, fmtv([2]any{ok, nullable(msg)}))
	}
	o.SetAllowedRemoteHosts([]string{"Example.COM"})
	for _, uri := range []string{"http://user@EXAMPLE.com:80/x", "http://other.com/x", "notaurl", "//example.com/x", "http://[::1]/x", "http://EXAMPLE.com.evil/x"} {
		ok, msg := o.ValidateRemoteUri(uri)
		line(&w, "validate", "validateRemoteUri_hosts", uri, fmtv([2]any{ok, nullable(msg)}))
	}

	return w.String()
}

// fresh is the Options::__construct of every case.
func fresh(rootDir, memLimit string) *dompdf.Options {
	o := dompdf.NewOptions(rootDir)
	o.SetImageByteSizeLimit(memLimit)
	return o
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
