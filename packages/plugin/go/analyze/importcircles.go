package analyze

import (
	"iter"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// Files that import one another in a circle do not all run before the first of them is used. A
// name that a CommonJS file imports is undefined until the other file has set it.

// importCircles numbers the circles of imports, and each file outside of a circle.
type importCircles map[*shimast.SourceFile]int

// canBeUnset reports whether an identifier names a variable of another file that may not have
// run yet: that file leads back to the one that reads.
func (analyzer *Analyzer) canBeUnset(identifier *shimast.Node, symbol *shimast.Symbol) bool {
	if symbol == nil || symbol.Flags()&shimast.SymbolFlagsAlias == noFlags {
		return false
	}

	declared := analyzer.withoutAlias(symbol)
	if declared == nil || declared.ValueDeclaration() == nil {
		return false
	}

	return analyzer.circleOf(sourceFileOf(identifier)) == analyzer.circleOf(sourceFileOf(declared.ValueDeclaration()))
}

func (analyzer *Analyzer) circleOf(file *shimast.SourceFile) int {
	if _, found := analyzer.importCircles[file]; !found {
		searchComponents(file, analyzer.importedFiles,
			func(other *shimast.SourceFile) bool {
				_, isFinished := analyzer.importCircles[other]

				return isFinished
			},
			func(circle []*shimast.SourceFile) {
				number := len(analyzer.importCircles)
				for _, member := range circle {
					analyzer.importCircles[member] = number
				}
			})
	}

	return analyzer.importCircles[file]
}

// importedFiles are the files whose code an import of a file runs.
func (analyzer *Analyzer) importedFiles(file *shimast.SourceFile) iter.Seq[*shimast.SourceFile] {
	return func(yield func(imported *shimast.SourceFile) bool) {
		for _, specifier := range moduleSpecifiers(analyzer.program, file) {
			if found := analyzer.importedFile(file, specifier); found != nil && !yield(found) {
				return
			}
		}
	}
}

// importedFile is the file whose code an import runs, or nil.
func (analyzer *Analyzer) importedFile(file *shimast.SourceFile, specifier *shimast.Node) *shimast.SourceFile {
	if importsOnlyTypes(specifier) {
		return nil
	}

	return findModule(analyzer.program, file, specifier).file
}
