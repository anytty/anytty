package desktop

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestDesktopImportGuard keeps the neutral desktop production tree free of
// Pion, SDP media packages and the WebRTC adapter. Test files may exercise the
// adapter, but every non-test Go file under access/desktop (including
// endpointhost) must stay transport-neutral.
func TestDesktopImportGuard(t *testing.T) {
	forbidden := []string{
		"github.com/pion/",
		"github.com/anytty/anytty/access/transport/webrtc",
	}
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == "testdata" {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imported := range parsed.Imports {
			importPath := strings.Trim(imported.Path.Value, `"`)
			for _, prefix := range forbidden {
				if importPath == prefix || strings.HasPrefix(importPath, prefix) {
					t.Errorf("%s imports forbidden transport dependency %s", filepath.ToSlash(path), importPath)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
