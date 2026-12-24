package analyze

import (
	"path/filepath"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// isStandardLibraryFile reports whether file is one of TypeScript's lib.*.d.ts files.
func isStandardLibraryFile(file *shimast.SourceFile) bool {
	return file != nil && file.IsDeclarationFile && strings.HasPrefix(filepath.Base(string(file.FileName())), "lib.")
}

func (analyzer *Analyzer) isLibraryFile(file *shimast.SourceFile) bool {
	return file != nil && analyzer.packageResolver.nameOf(string(file.FileName())) == settings.LibraryPackage
}

// isProjectFile reports whether file is application source: not a
// declaration file, not under node_modules and not the contract library.
func (analyzer *Analyzer) isProjectFile(file *shimast.SourceFile) bool {
	if file == nil || file.IsDeclarationFile {
		return false
	}

	name := filepath.ToSlash(string(file.FileName()))
	if strings.Contains(name, "/node_modules/") || strings.HasPrefix(name, "bundled:") {
		return false
	}

	return !analyzer.isLibraryFile(file)
}
