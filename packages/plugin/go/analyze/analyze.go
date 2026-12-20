// Package analyze runs the phase 1 rules over a loaded Program: explicit
// signatures (rule 1), no bare number/string (rule 2), contracts only from the
// library (rule 3), z3 proofs of return contracts (rule 5) and the runtime
// entry/exit checks (rule 6), honouring the exclude list (rule 7).
package analyze

import (
	"fmt"
	"path/filepath"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
	shimscanner "github.com/microsoft/typescript-go/shim/scanner"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/ts-contracts/plugin/config"
	"github.com/ts-contracts/plugin/diag"
	"github.com/ts-contracts/plugin/smt"
)

// Result is the outcome of analysing a Program.
type Result struct {
	Diagnostics []driver.Diagnostic
	// Rewritten maps absolute source file names to TypeScript text with the
	// runtime checks inserted. Files without checks are absent.
	Rewritten map[string]string
	// suppress lists TypeScript assignability errors at return positions of
	// contract functions; the plugin proves those returns instead.
	suppress map[string][][2]int
	Proved   int
}

// Analyzer holds per-run state.
type Analyzer struct {
	prog      *driver.Program
	checker   *shimchecker.Checker
	cwd       string
	opts      config.Options
	solver    *smt.Solver
	pkgs      *packages
	contracts map[*shimast.Node]*Contract
	diags     []driver.Diagnostic
	reported  map[string]bool
	stats     struct{ proved int }
}

// New creates an analyzer for prog.
func New(prog *driver.Program, cwd string, opts config.Options, solver *smt.Solver) *Analyzer {
	return &Analyzer{prog: prog, checker: prog.Checker, cwd: cwd, opts: opts, solver: solver,
		pkgs: newPackages(), contracts: map[*shimast.Node]*Contract{}, reported: map[string]bool{}}
}

func skipTrivia(text string, pos int) int { return shimscanner.SkipTrivia(text, pos) }

func (a *Analyzer) report(file *shimast.SourceFile, n *shimast.Node, code diag.Code, msg string) {
	start := skipTrivia(file.Text(), n.Pos())
	end := n.End()
	if end < start {
		end = start
	}
	key := fmt.Sprintf("%s:%d:%d:%s", file.FileName(), start, code, msg)
	if a.reported[key] {
		return
	}
	a.reported[key] = true
	if !strings.HasPrefix(msg, "[CP") {
		msg = diag.Message(code, msg)
	}
	a.diags = append(a.diags, driver.NewLintDiagnostic(file, start, end, int32(code), driver.SeverityError, msg))
}

func (a *Analyzer) location(file *shimast.SourceFile, n *shimast.Node) string {
	line, _ := shimscanner.GetECMALineAndByteOffsetOfPosition(file, skipTrivia(file.Text(), n.Pos()))
	name := string(file.FileName())
	if rel, err := filepath.Rel(a.cwd, name); err == nil && !strings.HasPrefix(rel, "..") {
		name = filepath.ToSlash(rel)
	}
	return fmt.Sprintf("%s:%d", name, line+1)
}

// isProjectFile reports whether file is application source: not a
// declaration file, not under node_modules and not the contract library.
func (a *Analyzer) isProjectFile(file *shimast.SourceFile) bool {
	if file == nil || file.IsDeclarationFile {
		return false
	}
	name := filepath.ToSlash(string(file.FileName()))
	if strings.Contains(name, "/node_modules/") || strings.HasPrefix(name, "bundled:") {
		return false
	}
	return !a.isLibraryFile(file)
}

// isGlobalLib reports whether an identifier resolves to the TypeScript
// standard library (for example the global Math object).
func (a *Analyzer) isGlobalLib(id *shimast.Node) bool {
	sym := a.checker.GetSymbolAtLocation(id)
	if sym == nil {
		return false
	}
	for _, d := range sym.Declarations() {
		f := sourceFileOf(d)
		if f == nil || !f.IsDeclarationFile {
			return false
		}
		base := filepath.Base(string(f.FileName()))
		if !strings.HasPrefix(base, "lib.") {
			return false
		}
	}
	return len(sym.Declarations()) > 0
}

// Run analyses every project file.
func (a *Analyzer) Run() *Result {
	res := &Result{Rewritten: map[string]string{}, suppress: map[string][][2]int{}}
	for _, file := range a.prog.SourceFiles() {
		if !a.isProjectFile(file) {
			continue
		}
		fe := newFileEdits(file)
		a.checkForeignContracts(file)
		var visit func(n *shimast.Node)
		visit = func(n *shimast.Node) {
			if shimast.IsFunctionLike(n) && n.Body() != nil || isRuleFunction(n) {
				a.function(res, fe, file, n)
			}
			n.ForEachChild(func(c *shimast.Node) bool { visit(c); return false })
		}
		visit(file.AsNode())
		if len(fe.edits) > 0 {
			res.Rewritten[string(file.FileName())] = fe.render()
		}
	}
	res.Diagnostics = a.diags
	res.Proved = a.stats.proved
	return res
}

func (a *Analyzer) function(res *Result, fe *fileEdits, file *shimast.SourceFile, fn *shimast.Node) {
	if isRuleFunction(fn) {
		a.checkSignature(file, fn)
	}
	name := functionName(fn)
	for _, param := range fn.Parameters() {
		pd := param.AsParameterDeclaration()
		if pd.Type == nil {
			continue
		}
		c := a.contractOf(pd.Type)
		if c != nil && c.Err != nil {
			a.report(file, pd.Type, diag.InvalidContractDef, fmt.Sprintf("Contract %s in %s has an invalid condition: %v", c.Name, LibraryPackage, c.Err))
		}
		if c == nil && a.containsContract(pd.Type) {
			a.report(file, pd.Type, diag.Unproven, diag.UnprovenReport{
				Location: a.location(file, param), Function: name, Obligation: "parameter " + nodeText(file, param.Name()),
				Condition: "contract nested in " + nodeText(file, pd.Type), Reason: "unsupported construct: contracts inside arrays, unions, objects or generics are checked in phase 2",
				Suggestion: "use the contract type directly as the parameter type",
			}.Format())
		}
		if c != nil && pd.DotDotDotToken != nil {
			a.report(file, param, diag.Unproven, diag.UnprovenReport{
				Location: a.location(file, param), Function: name, Obligation: "parameter " + nodeText(file, param.Name()),
				Condition: c.Label(), Reason: "unsupported construct: rest parameters are arrays (phase 2)",
			}.Format())
		}
	}
	var ret *Contract
	if t := fn.Type(); t != nil {
		ret = a.contractOf(t)
		if ret != nil && ret.Err != nil {
			a.report(file, t, diag.InvalidContractDef, fmt.Sprintf("Contract %s in %s has an invalid condition: %v", ret.Name, LibraryPackage, ret.Err))
			ret = nil
		}
		if ret == nil && a.containsContract(t) && fn.Body() != nil {
			a.report(file, t, diag.Unproven, diag.UnprovenReport{
				Location: a.location(file, t), Function: name, Obligation: "return value",
				Condition: "contract nested in " + nodeText(file, t), Reason: "unsupported construct: contracts inside Promise, arrays, unions, objects or generics are checked in later phases",
				Suggestion: "return the contract type directly",
			}.Format())
		}
	}
	if fn.Body() == nil {
		return
	}
	if ret != nil {
		a.proveFunction(file, fn, ret)
		a.recordSuppressions(res, file, fn, ret)
	}
	a.instrument(fe, fn, ret)
}

// containsContract reports whether a type annotation mentions a library
// contract anywhere other than at its top level.
func (a *Analyzer) containsContract(t *shimast.Node) bool {
	found := false
	var visit func(n *shimast.Node)
	visit = func(n *shimast.Node) {
		if found {
			return
		}
		if n.Kind == shimast.KindTypeReference && a.contractOf(n) != nil {
			found = true
			return
		}
		n.ForEachChild(func(c *shimast.Node) bool { visit(c); return false })
	}
	visit(t)
	return found
}

// recordSuppressions remembers the return positions whose TypeScript
// "number is not assignable to NonNegative" error is replaced by a proof.
func (a *Analyzer) recordSuppressions(res *Result, file *shimast.SourceFile, fn *shimast.Node, ret *Contract) {
	name := string(file.FileName())
	body := fn.Body()
	if body.Kind != shimast.KindBlock {
		res.suppress[name] = append(res.suppress[name], [2]int{body.Pos(), body.End()})
		return
	}
	var visit func(n *shimast.Node)
	visit = func(n *shimast.Node) {
		n.ForEachChild(func(c *shimast.Node) bool {
			if shimast.IsFunctionLike(c) {
				return false
			}
			if c.Kind == shimast.KindReturnStatement && c.AsReturnStatement().Expression != nil && a.baseTyped(c.AsReturnStatement().Expression, ret) {
				res.suppress[name] = append(res.suppress[name], [2]int{c.Pos(), c.End()})
			}
			visit(c)
			return false
		})
	}
	visit(body)
}

// baseTyped reports whether the checker types e as the contract's base type
// (number-like for number contracts, string-like for string contracts).
func (a *Analyzer) baseTyped(e *shimast.Node, c *Contract) bool {
	t := a.checker.GetTypeAtLocation(e)
	if t == nil {
		return false
	}
	flags := t.Flags()
	if c.Pred.Base == 0 {
		return flags&shimchecker.TypeFlagsNumberLike != 0
	}
	return flags&shimchecker.TypeFlagsStringLike != 0
}

// FilterTypeScript drops TS2322 errors at proved return positions.
func (r *Result) FilterTypeScript(diags []driver.Diagnostic) []driver.Diagnostic {
	out := diags[:0:0]
	for _, d := range diags {
		if d.Code == 2322 && d.Start != nil {
			drop := false
			for _, rg := range r.suppress[d.File] {
				if *d.Start >= rg[0] && *d.Start < rg[1] {
					drop = true
					break
				}
			}
			if drop {
				continue
			}
		}
		out = append(out, d)
	}
	return out
}
