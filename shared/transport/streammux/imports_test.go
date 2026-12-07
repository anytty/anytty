package streammux

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestImportsStayTransportNeutral is the package-level dependency guard: the
// production files may depend on the standard library and shared/transport
// only. In particular, wire/proto, Pion, Cloud, CLI and business packages must
// never appear here.
func TestImportsStayTransportNeutral(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package dir: %v", err)
	}
	const allowed = "github.com/anytty/anytty/shared/transport"
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), filepath.Clean(name), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, imported := range parsed.Imports {
			importPath := strings.Trim(imported.Path.Value, `"`)
			if importPath == allowed {
				continue
			}
			// Dotless module-style paths would slip past the stdlib heuristic
			// below, so reject the known local/private namespaces explicitly.
			if strings.HasPrefix(importPath, "anytty-cloud") ||
				strings.HasPrefix(importPath, "proto/") ||
				strings.HasPrefix(importPath, "pion/") {
				t.Errorf("%s imports forbidden namespace %s", name, importPath)
				continue
			}
			first := strings.SplitN(importPath, "/", 2)[0]
			if !strings.Contains(first, ".") {
				continue // standard library
			}
			t.Errorf("%s imports non-neutral package %s", name, importPath)
		}
	}
}
