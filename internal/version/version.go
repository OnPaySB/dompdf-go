// Package version reports the dompdf-go version: set at build time with
//
//	-ldflags "-X github.com/onpaysb/dompdf-go/internal/version.Version=v0.1.0"
//
// or, when empty, the module version from the build information (a binary
// built with `go install` or a program that depends on the module), else
// "dev".
package version

import (
	"runtime/debug"
	"strings"
	"sync"
)

// Module is the module path, which the build information is searched for.
const Module = "github.com/onpaysb/dompdf-go"

// Version is the release tag the binary was built from, set with -ldflags -X.
var Version = ""

// String returns the version without a leading "v", e.g. "0.1.0".
var String = sync.OnceValue(func() string {
	v := Version
	if v == "" {
		v = fromBuildInfo()
	}
	if v == "" {
		return "dev"
	}
	return strings.TrimPrefix(v, "v")
})

// Producer returns the PDF Producer entry, e.g. "dompdf-go 0.1.0".
func Producer() string {
	return "dompdf-go " + String()
}

// UserAgent returns the user agent of remote fetches, in place of dompdf's
// "Dompdf/<version> https://github.com/dompdf/dompdf".
func UserAgent() string {
	return "dompdf-go/" + String() + " https://" + Module
}

// fromBuildInfo returns the module version recorded in the binary, or "" for
// a development build.
func fromBuildInfo() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	if info.Main.Path == Module {
		return usable(info.Main.Version)
	}
	for _, dep := range info.Deps {
		if dep.Path == Module {
			if dep.Replace != nil {
				return usable(dep.Replace.Version)
			}
			return usable(dep.Version)
		}
	}
	return ""
}

// usable drops the placeholder version of a build from a working tree.
func usable(v string) string {
	if v == "(devel)" {
		return ""
	}
	return v
}
