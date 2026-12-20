package analyze

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/ts-contracts/plugin/diag"
	"github.com/ts-contracts/plugin/predicate"
	"github.com/ts-contracts/plugin/smt"
)

// unsupported records the first construct the phase 1 prover cannot encode.
type unsupported struct {
	node       *shimast.Node
	reason     string
	suggestion string
}

// obligation is one return value that must satisfy the return contract.
type obligation struct {
	node  *shimast.Node
	path  []smt.Term
	value smt.Term
}

type scope struct {
	vars   map[string]smt.Term
	parent *scope
}

func (s *scope) lookup(name string) (smt.Term, bool) {
	for ; s != nil; s = s.parent {
		if t, ok := s.vars[name]; ok {
			return t, true
		}
	}
	return smt.Term{}, false
}

func (s *scope) child() *scope { return &scope{vars: map[string]smt.Term{}, parent: s} }

// prover symbolically executes one function body.
type prover struct {
	a           *Analyzer
	file        *shimast.SourceFile
	fn          *shimast.Node
	name        string
	ret         *Contract
	decls       []smt.Decl
	hyps        []smt.Term
	hypText     []string
	observe     []smt.Observed
	opaque      []opaqueValue
	fresh       int
	obligations []obligation
	fail        *unsupported
}

type opaqueValue struct {
	name string
	what string
}

func (p *prover) unsupported(n *shimast.Node, reason, suggestion string) {
	if p.fail == nil {
		p.fail = &unsupported{node: n, reason: reason, suggestion: suggestion}
	}
}

func (p *prover) freshVar(prefix string, sort smt.Sort) smt.Term {
	p.fresh++
	name := fmt.Sprintf("|%s#%d|", prefix, p.fresh)
	p.decls = append(p.decls, smt.Decl{Name: name, Sort: sort})
	return smt.Var(name, sort)
}

func sortOfBase(b predicate.Base) smt.Sort {
	if b == predicate.BaseString {
		return smt.Str
	}
	return smt.Float
}

// proveFunction checks every return of fn against its return contract.
func (a *Analyzer) proveFunction(file *shimast.SourceFile, fn *shimast.Node, ret *Contract) {
	p := &prover{a: a, file: file, fn: fn, name: functionName(fn), ret: ret}
	env := &scope{vars: map[string]smt.Term{}}
	for _, param := range fn.Parameters() {
		pd := param.AsParameterDeclaration()
		if param.Name() == nil || param.Name().Kind != shimast.KindIdentifier {
			continue
		}
		name := param.Name().Text()
		if pd.Type == nil {
			continue
		}
		if c := a.contractOf(pd.Type); c != nil && c.Pred != nil && pd.QuestionToken == nil && pd.DotDotDotToken == nil {
			v := p.freshVar("param:"+name, sortOfBase(c.Pred.Base))
			p.hyps = append(p.hyps, smt.ApplyPredicate(c.Pred, v))
			p.hypText = append(p.hypText, name+": "+c.Label())
			p.observe = append(p.observe, smt.Observed{Label: name, Term: v})
			env.vars[name] = v
		} else if pd.Type.Kind == shimast.KindBooleanKeyword && pd.QuestionToken == nil && pd.DotDotDotToken == nil {
			v := p.freshVar("param:"+name, smt.Bool)
			p.observe = append(p.observe, smt.Observed{Label: name, Term: v})
			env.vars[name] = v
		}
	}
	if fn.ModifierFlags()&shimast.ModifierFlagsAsync != 0 || (fn.BodyData() != nil && fn.BodyData().AsteriskToken != nil) {
		p.unsupported(fn, "async functions and generators are not supported in phase 1", "")
	}
	body := fn.Body()
	if p.fail == nil && body != nil {
		if body.Kind == shimast.KindBlock {
			if !p.block(body.AsBlock().Statements.Nodes, env, nil) && p.fail == nil {
				p.unsupported(body, "a path can reach the end of the function without a return", "")
			}
		} else {
			p.ret_(body, body, env, nil)
		}
	}
	a.finish(p)
}

// block executes statements and reports whether every path terminated.
func (p *prover) block(stmts []*shimast.Node, env *scope, path []smt.Term) bool {
	env = env.child()
	for _, s := range stmts {
		if p.fail != nil {
			return true
		}
		switch s.Kind {
		case shimast.KindEmptyStatement:
		case shimast.KindReturnStatement:
			e := s.AsReturnStatement().Expression
			if e == nil {
				p.unsupported(s, "return without a value in a function with a contract return type", "")
				return true
			}
			p.ret_(s, e, env, path)
			return true
		case shimast.KindThrowStatement:
			return true
		case shimast.KindBlock:
			if p.block(s.AsBlock().Statements.Nodes, env, path) {
				return true
			}
		case shimast.KindIfStatement:
			is := s.AsIfStatement()
			cond, ok := p.expr(is.Expression, env)
			if !ok {
				return true
			}
			if cond.Sort != smt.Bool {
				p.unsupported(is.Expression, "a condition that is not a boolean (truthiness of numbers or strings)", "compare explicitly, for example x > 0 or s.length > 0")
				return true
			}
			thenPath := appendPath(path, cond)
			elsePath := appendPath(path, smt.Not(cond))
			thenDone := p.block([]*shimast.Node{is.ThenStatement}, env, thenPath)
			elseDone := false
			if is.ElseStatement != nil {
				elseDone = p.block([]*shimast.Node{is.ElseStatement}, env, elsePath)
			}
			switch {
			case thenDone && elseDone:
				return true
			case thenDone:
				path = elsePath
			case elseDone:
				path = thenPath
			}
		case shimast.KindVariableStatement:
			list := s.AsVariableStatement().DeclarationList
			if list.Flags&shimast.NodeFlagsConst == 0 {
				p.unsupported(s, "let and var declarations (mutable locals) are not supported in phase 1", "use const")
				return true
			}
			for _, d := range list.AsVariableDeclarationList().Declarations.Nodes {
				vd := d.AsVariableDeclaration()
				if d.Name() == nil || d.Name().Kind != shimast.KindIdentifier || vd.Initializer == nil {
					p.unsupported(d, "destructuring declarations are not supported in phase 1", "")
					return true
				}
				t, ok := p.expr(vd.Initializer, env)
				if !ok {
					return true
				}
				env.vars[d.Name().Text()] = t
			}
		case shimast.KindExpressionStatement:
			e := skipOuter(s.AsExpressionStatement().Expression)
			if e.Kind != shimast.KindCallExpression {
				p.unsupported(s, "expression statements other than calls (assignments, increments) are not supported in phase 1", "")
				return true
			}
			// A call statement cannot change the parameters or locals the
			// proof reads: they are immutable primitives. Its result is unused.
		default:
			p.unsupported(s, describeKind(s.Kind)+" is not supported in phase 1", "")
			return true
		}
	}
	return false
}

func appendPath(path []smt.Term, t smt.Term) []smt.Term {
	out := make([]smt.Term, len(path), len(path)+1)
	copy(out, path)
	return append(out, t)
}

func (p *prover) ret_(at, e *shimast.Node, env *scope, path []smt.Term) {
	v, ok := p.expr(e, env)
	if !ok {
		return
	}
	if v.Sort != sortOfBase(p.ret.Pred.Base) {
		p.unsupported(e, "the returned expression is not a "+p.ret.Pred.Base.String(), "")
		return
	}
	p.obligations = append(p.obligations, obligation{node: e, path: path, value: v})
}

func skipOuter(n *shimast.Node) *shimast.Node {
	for {
		switch n.Kind {
		case shimast.KindParenthesizedExpression:
			n = n.AsParenthesizedExpression().Expression
		case shimast.KindAsExpression, shimast.KindSatisfiesExpression, shimast.KindNonNullExpression, shimast.KindTypeAssertionExpression:
			// Type assertions do not change the value. They get no special
			// handling: entry and exit checks catch bad values at runtime.
			n = n.Expression()
		default:
			return n
		}
	}
}

func describeKind(k shimast.Kind) string {
	s := k.String()
	s = strings.TrimPrefix(s, "Kind")
	var b strings.Builder
	for i, r := range s {
		if i > 0 && r >= 'A' && r <= 'Z' {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return strings.ToLower(b.String())
}

// expr encodes an expression. On failure it records the unsupported
// construct and returns ok=false.
func (p *prover) expr(n *shimast.Node, env *scope) (smt.Term, bool) {
	n = skipOuter(n)
	switch n.Kind {
	case shimast.KindNumericLiteral:
		v, err := parseNumericLiteral(n.Text())
		if err != nil {
			p.unsupported(n, "numeric literal "+n.Text()+" could not be read", "")
			return smt.Term{}, false
		}
		return smt.Num(v), true
	case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		return smt.StrLit(n.Text()), true
	case shimast.KindTrueKeyword:
		return smt.BoolLit(true), true
	case shimast.KindFalseKeyword:
		return smt.BoolLit(false), true
	case shimast.KindIdentifier:
		name := n.Text()
		if t, ok := env.lookup(name); ok {
			return t, true
		}
		switch name {
		case "NaN":
			return smt.Num(math.NaN()), true
		case "Infinity":
			return smt.Num(math.Inf(1)), true
		}
		p.unsupported(n, "reference to "+name+", which is not a parameter with a contract, a boolean parameter or a local const (captured and module-level variables are not supported in phase 1)", "pass the value as a parameter with a contract type")
		return smt.Term{}, false
	case shimast.KindPrefixUnaryExpression:
		u := n.AsPrefixUnaryExpression()
		x, ok := p.expr(u.Operand, env)
		if !ok {
			return x, false
		}
		switch {
		case u.Operator == shimast.KindMinusToken && x.Sort == smt.Float:
			return smt.Neg(x), true
		case u.Operator == shimast.KindPlusToken && x.Sort == smt.Float:
			return x, true
		case u.Operator == shimast.KindExclamationToken && x.Sort == smt.Bool:
			return smt.Not(x), true
		}
		p.unsupported(n, "unary operator on this operand type is not supported in phase 1", "")
		return smt.Term{}, false
	case shimast.KindBinaryExpression:
		return p.binary(n, env)
	case shimast.KindConditionalExpression:
		ce := n.AsConditionalExpression()
		c, ok := p.expr(ce.Condition, env)
		if !ok {
			return c, false
		}
		if c.Sort != smt.Bool {
			p.unsupported(ce.Condition, "a condition that is not a boolean (truthiness of numbers or strings)", "compare explicitly, for example x > 0")
			return smt.Term{}, false
		}
		t, ok := p.expr(ce.WhenTrue, env)
		if !ok {
			return t, false
		}
		f, ok := p.expr(ce.WhenFalse, env)
		if !ok {
			return f, false
		}
		if t.Sort != f.Sort {
			p.unsupported(n, "a conditional whose branches have different types", "")
			return smt.Term{}, false
		}
		return smt.Ite(c, t, f), true
	case shimast.KindPropertyAccessExpression:
		pa := n.AsPropertyAccessExpression()
		if pa.Name() != nil && pa.Name().Text() == "length" && pa.QuestionDotToken == nil {
			s, ok := p.expr(pa.Expression, env)
			if !ok {
				return s, false
			}
			if s.Sort == smt.Str {
				return smt.Length(s), true
			}
		}
		p.unsupported(n, "property access is not supported in phase 1 (objects and arrays are phase 2)", "")
		return smt.Term{}, false
	case shimast.KindCallExpression:
		return p.call(n, env)
	case shimast.KindArrowFunction, shimast.KindFunctionExpression:
		p.unsupported(n, "nested functions are not supported in phase 1", "move the function to module level and give it a contract")
		return smt.Term{}, false
	case shimast.KindAwaitExpression:
		p.unsupported(n, "await (async/Promise) is not supported in phase 1", "")
		return smt.Term{}, false
	case shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression:
		p.unsupported(n, "object and array literals are not supported in phase 1 (structural checks are phase 2)", "")
		return smt.Term{}, false
	}
	p.unsupported(n, describeKind(n.Kind)+" is not supported in phase 1", "")
	return smt.Term{}, false
}

func (p *prover) binary(n *shimast.Node, env *scope) (smt.Term, bool) {
	be := n.AsBinaryExpression()
	op := be.OperatorToken.Kind
	switch op {
	case shimast.KindEqualsEqualsToken, shimast.KindExclamationEqualsToken:
		p.unsupported(n, "loose equality (== and !=) is not supported", "use === or !==")
		return smt.Term{}, false
	}
	l, ok := p.expr(be.Left, env)
	if !ok {
		return l, false
	}
	r, ok := p.expr(be.Right, env)
	if !ok {
		return r, false
	}
	bad := func(what string) (smt.Term, bool) {
		p.unsupported(n, what, "")
		return smt.Term{}, false
	}
	switch op {
	case shimast.KindPlusToken:
		if l.Sort == smt.Float && r.Sort == smt.Float {
			return smt.Arith("+", l, r), true
		}
		if l.Sort == smt.Str && r.Sort == smt.Str {
			return smt.Concat(l, r), true
		}
		return bad("+ with mixed operand types (implicit number to string conversion) is not supported in phase 1")
	case shimast.KindMinusToken, shimast.KindAsteriskToken, shimast.KindSlashToken:
		if l.Sort == smt.Float && r.Sort == smt.Float {
			return smt.Arith(map[shimast.Kind]string{shimast.KindMinusToken: "-", shimast.KindAsteriskToken: "*", shimast.KindSlashToken: "/"}[op], l, r), true
		}
		return bad("arithmetic on non-numbers is not supported")
	case shimast.KindLessThanToken, shimast.KindLessThanEqualsToken, shimast.KindGreaterThanToken, shimast.KindGreaterThanEqualsToken:
		if l.Sort == smt.Float && r.Sort == smt.Float {
			return smt.Compare(map[shimast.Kind]string{shimast.KindLessThanToken: "<", shimast.KindLessThanEqualsToken: "<=", shimast.KindGreaterThanToken: ">", shimast.KindGreaterThanEqualsToken: ">="}[op], l, r), true
		}
		return bad("relational comparison of non-numbers is not supported in phase 1")
	case shimast.KindEqualsEqualsEqualsToken, shimast.KindExclamationEqualsEqualsToken:
		if l.Sort != r.Sort {
			return bad("=== between different types is not supported in phase 1")
		}
		var eq smt.Term
		if l.Sort == smt.Float {
			eq = smt.Compare("===", l, r)
		} else {
			eq = smt.Eq(l, r)
		}
		if op == shimast.KindExclamationEqualsEqualsToken {
			return smt.Not(eq), true
		}
		return eq, true
	case shimast.KindAmpersandAmpersandToken, shimast.KindBarBarToken:
		if l.Sort == smt.Bool && r.Sort == smt.Bool {
			if op == shimast.KindAmpersandAmpersandToken {
				return smt.And(l, r), true
			}
			return smt.Or(l, r), true
		}
		return bad("&& and || on non-boolean operands are not supported in phase 1")
	}
	return bad("operator " + strings.TrimSpace(nodeText(p.file, be.OperatorToken)) + " is not supported in phase 1")
}

func (p *prover) call(n *shimast.Node, env *scope) (smt.Term, bool) {
	ce := n.AsCallExpression()
	callee := skipOuter(ce.Expression)
	if ce.QuestionDotToken != nil {
		p.unsupported(n, "optional calls are not supported in phase 1", "")
		return smt.Term{}, false
	}
	// Math builtins with exact IEEE 754 / ECMAScript semantics.
	if callee.Kind == shimast.KindPropertyAccessExpression {
		pa := callee.AsPropertyAccessExpression()
		obj := skipOuter(pa.Expression)
		if obj.Kind == shimast.KindIdentifier && obj.Text() == "Math" && p.a.isGlobalLib(obj) {
			if _, shadowed := env.lookup("Math"); !shadowed {
				args := make([]smt.Term, 0, len(ce.Arguments.Nodes))
				for _, arg := range ce.Arguments.Nodes {
					t, ok := p.expr(arg, env)
					if !ok {
						return t, false
					}
					if t.Sort != smt.Float {
						p.unsupported(arg, "Math functions take numbers", "")
						return smt.Term{}, false
					}
					args = append(args, t)
				}
				if t, ok := smt.MathCall(pa.Name().Text(), args); ok {
					return t, true
				}
				p.unsupported(n, "Math."+pa.Name().Text()+" with "+strconv.Itoa(len(args))+" argument(s) is not supported (supported: abs, floor, ceil, trunc, round, and two-argument min and max)", "")
				return smt.Term{}, false
			}
		}
	}
	sym := resolveValueSymbol(p.a, callee)
	if sym == nil {
		p.unsupported(n, "call to an unresolved function", "")
		return smt.Term{}, false
	}
	decl := sym.ValueDeclaration()
	if decl == nil && len(sym.Declarations()) > 0 {
		decl = sym.Declarations()[0]
	}
	if decl == nil {
		p.unsupported(n, "call to an unresolved function", "")
		return smt.Term{}, false
	}
	declFile := sourceFileOf(decl)
	calleeName := nodeText(p.file, callee)
	fnNode := decl
	if decl.Kind == shimast.KindVariableDeclaration && decl.Initializer() != nil {
		init := skipOuter(decl.Initializer())
		if init.Kind == shimast.KindArrowFunction || init.Kind == shimast.KindFunctionExpression {
			fnNode = init
		}
	}
	if declFile != nil {
		if pkg := p.a.pkgs.dependencyPackage(string(declFile.FileName())); pkg != "" && p.a.opts.Excluded(pkg) {
			sort, ok := sortOfReturnType(p.a, fnNode)
			if !ok {
				p.unsupported(n, "the result of excluded call "+calleeName+" is not a number, string or boolean", "")
				return smt.Term{}, false
			}
			v := p.freshVar("opaque:"+calleeName, sort)
			p.opaque = append(p.opaque, opaqueValue{name: v.S, what: calleeName + "(...) from excluded package " + pkg})
			return v, true
		}
	}
	if !shimast.IsFunctionLike(fnNode) || fnNode.Type() == nil {
		p.unsupported(n, "call to "+calleeName+", which has no contract return type", "give "+calleeName+" a return type from "+LibraryPackage+", or add its package to \"exclude\"")
		return smt.Term{}, false
	}
	c := p.a.contractOf(fnNode.Type())
	if c == nil || c.Pred == nil {
		suggestion := "give " + calleeName + " a return type from " + LibraryPackage
		if declFile != nil && p.a.pkgs.dependencyPackage(string(declFile.FileName())) != "" && !p.a.isProjectFile(declFile) {
			suggestion += ", or add its package (" + p.a.pkgs.dependencyPackage(string(declFile.FileName())) + ") to \"exclude\""
		}
		p.unsupported(n, "call to "+calleeName+", whose return type has no contract", suggestion)
		return smt.Term{}, false
	}
	v := p.freshVar("call:"+calleeName, sortOfBase(c.Pred.Base))
	p.hyps = append(p.hyps, smt.ApplyPredicate(c.Pred, v))
	p.hypText = append(p.hypText, calleeName+"(...): "+c.Label())
	return v, true
}

func sortOfReturnType(a *Analyzer, fn *shimast.Node) (smt.Sort, bool) {
	if !shimast.IsFunctionLike(fn) || fn.Type() == nil {
		return 0, false
	}
	t := fn.Type()
	if c := a.contractOf(t); c != nil && c.Pred != nil {
		return sortOfBase(c.Pred.Base), true
	}
	switch t.Kind {
	case shimast.KindNumberKeyword:
		return smt.Float, true
	case shimast.KindStringKeyword:
		return smt.Str, true
	case shimast.KindBooleanKeyword:
		return smt.Bool, true
	}
	return 0, false
}

func resolveValueSymbol(a *Analyzer, callee *shimast.Node) *shimast.Symbol {
	target := callee
	if callee.Kind == shimast.KindPropertyAccessExpression {
		target = callee.AsPropertyAccessExpression().Name()
	}
	sym := a.checker.GetSymbolAtLocation(target)
	if sym != nil && sym.Flags()&shimast.SymbolFlagsAlias != 0 {
		sym = a.checker.SkipAlias(sym)
	}
	return sym
}

// parseNumericLiteral reads a JavaScript numeric literal exactly as the
// engine does (decimal, exponent, hex, octal, binary, separators).
func parseNumericLiteral(text string) (float64, error) {
	t := strings.ReplaceAll(text, "_", "")
	lower := strings.ToLower(t)
	for _, prefix := range []struct {
		p    string
		base int
	}{{"0x", 16}, {"0o", 8}, {"0b", 2}} {
		if strings.HasPrefix(lower, prefix.p) {
			u, err := strconv.ParseUint(t[2:], prefix.base, 64)
			if err != nil {
				return 0, err
			}
			return float64(u), nil
		}
	}
	return strconv.ParseFloat(t, 64)
}

// finish runs the solver on every obligation and reports CP100 / CP200.
func (a *Analyzer) finish(p *prover) {
	cond := p.ret.Label()
	loc := func(n *shimast.Node) string { return a.location(p.file, n) }
	if p.fail != nil {
		a.report(p.file, p.fail.node, diag.Unproven, diag.UnprovenReport{
			Location: loc(p.fail.node), Function: p.name, Obligation: "return value", Condition: cond,
			Hypotheses: p.hypText, Reason: "unsupported construct: " + p.fail.reason, Suggestion: p.fail.suggestion,
		}.Format())
		return
	}
	for _, ob := range p.obligations {
		hyps := append(append([]smt.Term{}, p.hyps...), ob.path...)
		observe := append(append([]smt.Observed{}, p.observe...), smt.Observed{Label: "returns", Term: ob.value})
		res, err := a.solver.Check(smt.Query{Decls: p.decls, Hyps: hyps, Goal: smt.ApplyPredicate(p.ret.Pred, ob.value), Observe: observe})
		if err != nil {
			a.report(p.file, ob.node, diag.Unproven, diag.UnprovenReport{
				Location: loc(ob.node), Function: p.name, Obligation: "return value", Condition: cond,
				Hypotheses: p.hypText, Reason: "the solver failed: " + err.Error(), Suggestion: "check the z3 installation (see the z3Path option)",
			}.Format())
			continue
		}
		switch res.Status {
		case smt.Proved:
			a.stats.proved++
		case smt.Unknown:
			a.report(p.file, ob.node, diag.Unproven, diag.UnprovenReport{
				Location: loc(ob.node), Function: p.name, Obligation: "return value", Condition: cond,
				Hypotheses: p.hypText, Reason: "z3 answered unknown: " + res.Reason,
				Suggestion: suggestionForUnknown(res.Reason),
			}.Format())
		case smt.Disproved:
			ce := renderModel(res.Model)
			var opaque []string
			for _, o := range p.opaque {
				if strings.Contains(ob.value.S, o.name) || pathMentions(ob.path, o.name) {
					opaque = append(opaque, o.what)
				}
			}
			if len(opaque) > 0 {
				a.report(p.file, ob.node, diag.Unproven, diag.UnprovenReport{
					Location: loc(ob.node), Function: p.name, Obligation: "return value", Condition: cond,
					Hypotheses: p.hypText, Reason: "the proof depends on unanalysed values: " + strings.Join(opaque, ", "),
					Candidate:  ce,
					Suggestion: "guard the unanalysed value before returning it, for example with a comparison and a fallback",
				}.Format())
				continue
			}
			a.report(p.file, ob.node, diag.Disproved, diag.DisprovedReport{
				Location: loc(ob.node), Function: p.name, Obligation: "return value", Condition: cond,
				Hypotheses: p.hypText, Counterexample: ce,
			}.Format())
		}
	}
}

func pathMentions(path []smt.Term, name string) bool {
	for _, t := range path {
		if strings.Contains(t.S, name) {
			return true
		}
	}
	return false
}

func renderModel(vals []smt.Value) string {
	parts := make([]string, 0, len(vals))
	for _, v := range vals {
		if v.Label == "returns" {
			continue
		}
		parts = append(parts, v.Label+" = "+v.Text)
	}
	s := strings.Join(parts, ", ")
	for _, v := range vals {
		if v.Label == "returns" {
			s += " => returns " + v.Text
		}
	}
	return s
}

func suggestionForUnknown(reason string) string {
	if strings.Contains(reason, "rlimit") {
		return "simplify the expression, split it into smaller functions with contracts, or raise the \"rlimit\" option"
	}
	return "simplify the expression (nonlinear floating-point arithmetic is hard for the solver)"
}
