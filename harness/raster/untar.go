package raster

import (
	"archive/tar"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// untarPNGs writes p-N.png entries of a tar stream as prefix-N.png.
func untarPNGs(data []byte, prefix string) error {
	tr := tar.NewReader(bytes.NewReader(data))
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.Base(h.Name)
		if !strings.HasPrefix(name, "p-") || !strings.HasSuffix(name, ".png") {
			continue
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			return err
		}
		if err := os.WriteFile(prefix+name[1:], b, 0o644); err != nil {
			return err
		}
	}
}
