package analyze

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// edit replaces text[pos:pos+del] with text.
type edit struct {
	pos  int
	del  int
	text string
	seq  int
}

// fileEdits collects the runtime checks for one source file.
type fileEdits struct {
	file    *shimast.SourceFile
	prefix  string
	edits   []edit
	helpers map[string]*Contract
}

func newFileEdits(file *shimast.SourceFile) *fileEdits {
	sum := sha256.Sum256([]byte(file.FileName()))
	return &fileEdits{file: file, prefix: "__tsContracts_" + hex.EncodeToString(sum[:4]) + "_", helpers: map[string]*Contract{}}
}

func (f *fileEdits) add(pos, del int, text string) {
	f.edits = append(f.edits, edit{pos: pos, del: del, text: text, seq: len(f.edits)})
}

func (f *fileEdits) helper(c *Contract) string {
	f.helpers[c.Name] = c
	return f.prefix + c.Name
}

// jsString renders s as a JavaScript string literal (JSON escaping, which
// also escapes U+2028 and U+2029).
func jsString(s string) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}

// checkCall renders a call of the generated check for value expression v.
func (f *fileEdits) checkCall(c *Contract, v, site string) string {
	return f.helper(c) + "(" + v + ", " + jsString(site) + ")"
}

// instrument adds entry checks for every parameter and exit checks for every
// return whose declared type has a condition (a library contract or a bare
// number, string or boolean). All insertions
// stay on their original line, so emitted line numbers are unchanged.
func (a *Analyzer) instrument(fe *fileEdits, fn *shimast.Node, ret *Contract) {
	body := fn.Body()
	if body == nil {
		return
	}
	name := functionName(fn)
	var entry []string
	for _, param := range fn.Parameters() {
		pd := param.AsParameterDeclaration()
		if pd.Type == nil || param.Name() == nil || param.Name().Kind != shimast.KindIdentifier || pd.DotDotDotToken != nil || param.Name().Text() == "this" {
			continue
		}
		c := a.conditionOf(pd.Type)
		if c == nil || c.Err != nil {
			continue
		}
		pname := param.Name().Text()
		site := name + " parameter " + pname + " (" + a.location(fe.file, param) + ")"
		call := fe.checkCall(c, pname, site)
		if pd.QuestionToken != nil {
			call = "(" + pname + " === undefined || " + call + ")"
		}
		entry = append(entry, call)
	}
	text := fe.file.Text()
	if body.Kind == shimast.KindBlock {
		at := skipTrivia(text, body.Pos()) + 1 // after "{"
		if fn.Kind == shimast.KindConstructor {
			// Keep a leading super(...) call first.
			stmts := body.AsBlock().Statements.Nodes
			if len(stmts) > 0 && isSuperCall(stmts[0]) {
				at = stmts[0].End()
			}
		}
		if len(entry) > 0 {
			fe.add(at, 0, " "+strings.Join(entry, "; ")+";")
		}
		if ret != nil {
			a.wrapReturns(fe, fn, body, ret, name)
		}
		return
	}
	// Expression-bodied arrow function.
	start := skipTrivia(text, body.Pos())
	prefix := "("
	for _, e := range entry {
		prefix += e + ", "
	}
	if ret != nil {
		site := name + " return value (" + a.location(fe.file, body) + ")"
		fe.add(start, 0, prefix+fe.helper(ret)+"((")
		fe.add(body.End(), 0, "), "+jsString(site)+"))")
	} else if len(entry) > 0 {
		fe.add(start, 0, prefix+"(")
		fe.add(body.End(), 0, "))")
	}
}

func isSuperCall(s *shimast.Node) bool {
	if s.Kind != shimast.KindExpressionStatement {
		return false
	}
	e := s.AsExpressionStatement().Expression
	return e.Kind == shimast.KindCallExpression && e.AsCallExpression().Expression.Kind == shimast.KindSuperKeyword
}

func (a *Analyzer) wrapReturns(fe *fileEdits, fn, n *shimast.Node, ret *Contract, name string) {
	n.ForEachChild(func(child *shimast.Node) bool {
		if shimast.IsFunctionLike(child) || child.Kind == shimast.KindClassDeclaration || child.Kind == shimast.KindClassExpression {
			return false
		}
		if child.Kind == shimast.KindReturnStatement {
			if e := child.AsReturnStatement().Expression; e != nil {
				start := skipTrivia(fe.file.Text(), e.Pos())
				site := name + " return value (" + a.location(fe.file, e) + ")"
				fe.add(start, 0, fe.helper(ret)+"((")
				fe.add(e.End(), 0, "), "+jsString(site)+")")
			}
		}
		a.wrapReturns(fe, fn, child, ret, name)
		return false
	})
}

// render applies the edits and appends the check helpers on a new last line.
func (f *fileEdits) render() string {
	text := f.file.Text()
	edits := append([]edit(nil), f.edits...)
	sort.SliceStable(edits, func(i, j int) bool {
		if edits[i].pos != edits[j].pos {
			return edits[i].pos > edits[j].pos
		}
		return edits[i].seq > edits[j].seq
	})
	for _, e := range edits {
		text = text[:e.pos] + e.text + text[e.pos+e.del:]
	}
	names := make([]string, 0, len(f.helpers))
	for n := range f.helpers {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString(text)
	if len(names) > 0 {
		b.WriteString("\n")
		for _, n := range names {
			b.WriteString(helperSource(f.prefix+n, f.helpers[n]))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// helperSource generates one runtime check: the typeof of the base type and,
// for a library contract, the condition generated from the parsed predicate AST.
// The predicate's source text never reaches the output; the message uses the
// canonical rendering of the AST, as a JSON-escaped string literal.
func helperSource(name string, c *Contract) string {
	label := jsString("[ts-contracts] contract " + c.Label() + " violated at ")
	check := "typeof v === " + jsString(c.Primitive)
	if c.Pred != nil {
		check += " && " + c.Pred.JS("v")
	}
	return "function " + name + "(value: unknown, site: string): any { const v: any = value; if (!(" + check + ")) { " +
		"const e = new RangeError(" + label + " + site + \": got \" + (typeof v === \"number\" ? (v === 0 && 1 / v < 0 ? \"-0\" : \"\" + v) : typeof v === \"string\" ? JSON.stringify(v) : typeof v)); " +
		"e.name = \"ContractViolation\"; throw e; } return value; } "
}
