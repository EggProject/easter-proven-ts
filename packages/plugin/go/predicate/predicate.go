// Package predicate parses contract conditions written in the contract type
// library (for example "Number.isInteger(n) && n > 0") with a whitelisted
// grammar. The parsed AST is the single source for both the SMT encoding and
// the generated runtime check. Predicate text is never copied into emitted
// JavaScript: anything outside the grammar is a parse error.
//
// Grammar (precedence from low to high):
//
//	or             := and ("||" and)*;
//	and            := not ("&&" not)*;
//	not            := "!" not | compare;
//	compare        := additive (("<" | "<=" | ">" | ">=" | "===" | "!==") additive)?;
//	additive       := multiplicative (("+" | "-") multiplicative)*;
//	multiplicative := unary (("*" | "/") unary)*;
//	unary          := "-" unary | primary;
//	primary        := NUMBER | "true" | "false" | BINDER | BINDER ".length"
//	                | ("Number.isInteger" | "Number.isFinite") "(" or ")"
//	                | "(" or ")";
//
// BINDER is "n" for number contracts and "s" for string contracts.
package predicate

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Base is the runtime base type of a contract.
type Base int

const (
	BaseNumber Base = iota
	BaseString
)

func (base Base) String() string {
	if base == BaseString {
		return "string"
	}

	return "number"
}

// Binder returns the only identifier a predicate over this base may use.
func (base Base) Binder() string {
	if base == BaseString {
		return "s"
	}

	return "n"
}

// Sort is the static type of a predicate subexpression.
type Sort int

const (
	SortNumber Sort = iota
	SortBoolean
	SortString
)

// Op enumerates the whitelisted operators and calls.
type Operator string

const (
	OperatorOr             Operator = "||"
	OperatorAnd            Operator = "&&"
	OperatorNot            Operator = "!"
	OperatorLessThan       Operator = "<"
	OperatorLessOrEqual    Operator = "<="
	OperatorGreaterThan    Operator = ">"
	OperatorGreaterOrEqual Operator = ">="
	OperatorEqual          Operator = "==="
	OperatorNotEqual       Operator = "!=="
	OperatorAdd            Operator = "+"
	OperatorSubtract       Operator = "-"
	OperatorMultiply       Operator = "*"
	OperatorDivide         Operator = "/"
	OperatorNegate         Operator = "neg"
	OperatorIsInteger      Operator = "Number.isInteger"
	OperatorIsFinite       Operator = "Number.isFinite"
	OperatorLength         Operator = "length"
)

// Expr is a node of the predicate AST.
type Expression struct {
	Operator  Operator
	Token     string
	Arguments []*Expression
	Kind      ExpressionKind
	Number    float64
	Sort      Sort
	Boolean   bool
}

// ExprKind discriminates Expr.
type ExpressionKind int

const (
	KindNumber ExpressionKind = iota
	KindBoolean
	KindBinder
	KindApply
)

// Predicate is a parsed, type-checked contract condition.
type Predicate struct {
	Root   *Expression
	Source string
	Base   Base
}

// Parse parses and type-checks src as a condition over base. The result is
// always boolean-sorted.
func Parse(source string, base Base) (*Predicate, error) {
	tokens, parseError := tokenize(source)
	if parseError != nil {
		return nil, parseError
	}

	parser := &parser{tokens: tokens, base: base}

	expression, parseError := parser.or()
	if parseError != nil {
		return nil, parseError
	}

	if parser.peek().kind != tokenEnd {
		return nil, fmt.Errorf("unexpected %q at offset %d", parser.peek().text, parser.peek().position)
	}

	if expression.Sort != SortBoolean {
		return nil, errors.New("condition must be boolean")
	}

	return &Predicate{Base: base, Source: source, Root: expression}, nil
}

type tokenKind int

const (
	tokenEnd tokenKind = iota
	tokenNumber
	tokenIdentifier
	tokenOperator
)

type token struct {
	text     string
	kind     tokenKind
	position int
}

var operators = []string{"===", "!==", "<=", ">=", "&&", "||", "<", ">", "!", "+", "-", "*", "/", "(", ")", "."}

func tokenize(source string) ([]token, error) {
	var out []token

	index := 0
	for index < len(source) {
		character := source[index]
		switch {
		case character == ' ' || character == '\t' || character == '\n' || character == '\r':
			index++
		case character >= '0' && character <= '9':
			innerIndex := index
			for innerIndex < len(source) && (source[innerIndex] >= '0' && source[innerIndex] <= '9' || source[innerIndex] == '.') {
				innerIndex++
			}

			out = append(out, token{kind: tokenNumber, text: source[index:innerIndex], position: index})
			index = innerIndex
		case character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character == '_':
			innerIndex := index
			for innerIndex < len(source) && (source[innerIndex] >= 'a' && source[innerIndex] <= 'z' || source[innerIndex] >= 'A' && source[innerIndex] <= 'Z' || source[innerIndex] >= '0' && source[innerIndex] <= '9' || source[innerIndex] == '_') {
				innerIndex++
			}

			out = append(out, token{kind: tokenIdentifier, text: source[index:innerIndex], position: index})
			index = innerIndex
		default:
			matched := false

			for _, operator := range operators {
				if strings.HasPrefix(source[index:], operator) {
					out = append(out, token{kind: tokenOperator, text: operator, position: index})
					index += len(operator)
					matched = true

					break
				}
			}

			if !matched {
				return nil, fmt.Errorf(
					"character %q at offset %d is not allowed in a contract condition",
					character,
					index,
				)
			}
		}
	}

	return append(out, token{kind: tokenEnd, text: "", position: len(source)}), nil
}

type parser struct {
	tokens []token
	index  int
	base   Base
}

func (parser *parser) peek() token { return parser.tokens[parser.index] }
func (parser *parser) next() token {
	current := parser.tokens[parser.index]
	parser.index++

	return current
}

func (parser *parser) isOperator(text string) bool {
	current := parser.peek()

	return current.kind == tokenOperator && current.text == text
}

func (parser *parser) expectOperator(text string) error {
	if !parser.isOperator(text) {
		return fmt.Errorf("expected %q at offset %d, found %q", text, parser.peek().position, parser.peek().text)
	}

	parser.index++

	return nil
}

func apply(operator Operator, sort Sort, arguments ...*Expression) *Expression {
	return &Expression{Kind: KindApply, Operator: operator, Sort: sort, Arguments: arguments}
}

func want(expression *Expression, sort Sort, what string) error {
	if expression.Sort != sort {
		return fmt.Errorf("%s expects a %s operand", what, sortName(sort))
	}

	return nil
}

func sortName(sort Sort) string {
	switch sort {
	case SortBoolean:
		return "boolean"
	case SortString:
		return "string"
	}

	return "number"
}

func (parser *parser) or() (*Expression, error) {
	left, orError := parser.and()
	if orError != nil {
		return nil, orError
	}

	for parser.isOperator("||") {
		parser.next()

		right, orError := parser.and()
		if orError != nil {
			return nil, orError
		}

		if orError := want(left, SortBoolean, "||"); orError != nil {
			return nil, orError
		}

		if orError := want(right, SortBoolean, "||"); orError != nil {
			return nil, orError
		}

		left = apply(OperatorOr, SortBoolean, left, right)
	}

	return left, nil
}

func (parser *parser) and() (*Expression, error) {
	left, andError := parser.not()
	if andError != nil {
		return nil, andError
	}

	for parser.isOperator("&&") {
		parser.next()

		right, andError := parser.not()
		if andError != nil {
			return nil, andError
		}

		if andError := want(left, SortBoolean, "&&"); andError != nil {
			return nil, andError
		}

		if andError := want(right, SortBoolean, "&&"); andError != nil {
			return nil, andError
		}

		left = apply(OperatorAnd, SortBoolean, left, right)
	}

	return left, nil
}

func (parser *parser) not() (*Expression, error) {
	if parser.isOperator("!") {
		parser.next()

		expression, notError := parser.not()
		if notError != nil {
			return nil, notError
		}

		if notError := want(expression, SortBoolean, "!"); notError != nil {
			return nil, notError
		}

		return apply(OperatorNot, SortBoolean, expression), nil
	}

	return parser.compare()
}

func (parser *parser) compare() (*Expression, error) {
	left, compareError := parser.additive()
	if compareError != nil {
		return nil, compareError
	}

	for _, operator := range []Operator{OperatorEqual, OperatorNotEqual, OperatorLessOrEqual, OperatorGreaterOrEqual, OperatorLessThan, OperatorGreaterThan} {
		if parser.isOperator(string(operator)) {
			parser.next()

			right, compareError := parser.additive()
			if compareError != nil {
				return nil, compareError
			}

			if compareError := want(left, SortNumber, string(operator)); compareError != nil {
				return nil, compareError
			}

			if compareError := want(right, SortNumber, string(operator)); compareError != nil {
				return nil, compareError
			}

			return apply(operator, SortBoolean, left, right), nil
		}
	}

	return left, nil
}

func (parser *parser) additive() (*Expression, error) {
	left, additiveError := parser.multiplicative()
	if additiveError != nil {
		return nil, additiveError
	}

	for parser.isOperator("+") || parser.isOperator("-") {
		operator := Operator(parser.next().text)

		right, additiveError := parser.multiplicative()
		if additiveError != nil {
			return nil, additiveError
		}

		if additiveError := want(left, SortNumber, string(operator)); additiveError != nil {
			return nil, additiveError
		}

		if additiveError := want(right, SortNumber, string(operator)); additiveError != nil {
			return nil, additiveError
		}

		left = apply(operator, SortNumber, left, right)
	}

	return left, nil
}

func (parser *parser) multiplicative() (*Expression, error) {
	left, multiplicativeError := parser.unary()
	if multiplicativeError != nil {
		return nil, multiplicativeError
	}

	for parser.isOperator("*") || parser.isOperator("/") {
		operator := Operator(parser.next().text)

		right, multiplicativeError := parser.unary()
		if multiplicativeError != nil {
			return nil, multiplicativeError
		}

		if multiplicativeError := want(left, SortNumber, string(operator)); multiplicativeError != nil {
			return nil, multiplicativeError
		}

		if multiplicativeError := want(right, SortNumber, string(operator)); multiplicativeError != nil {
			return nil, multiplicativeError
		}

		left = apply(operator, SortNumber, left, right)
	}

	return left, nil
}

func (parser *parser) unary() (*Expression, error) {
	if parser.isOperator("-") {
		parser.next()

		expression, unaryError := parser.unary()
		if unaryError != nil {
			return nil, unaryError
		}

		if unaryError := want(expression, SortNumber, "unary -"); unaryError != nil {
			return nil, unaryError
		}

		return apply(OperatorNegate, SortNumber, expression), nil
	}

	return parser.primary()
}

func (parser *parser) primary() (*Expression, error) {
	current := parser.next()
	switch current.kind {
	case tokenNumber:
		if strings.Count(current.text, ".") > 1 || strings.HasSuffix(current.text, ".") {
			return nil, fmt.Errorf("malformed number %q", current.text)
		}

		number, primaryError := strconv.ParseFloat(current.text, 64)
		if primaryError != nil || math.IsInf(number, 0) {
			return nil, fmt.Errorf("malformed number %q", current.text)
		}

		return &Expression{Kind: KindNumber, Number: number, Sort: SortNumber, Token: current.text}, nil
	case tokenIdentifier:
		switch current.text {
		case "true", "false":
			return &Expression{Kind: KindBoolean, Boolean: current.text == "true", Sort: SortBoolean}, nil
		case "Number":
			if primaryError := parser.expectOperator("."); primaryError != nil {
				return nil, primaryError
			}

			functionNode := parser.next()

			var operator Operator

			switch functionNode.text {
			case "isInteger":
				operator = OperatorIsInteger
			case "isFinite":
				operator = OperatorIsFinite
			default:
				return nil, fmt.Errorf("Number.%s is not allowed in a contract condition", functionNode.text)
			}

			if primaryError := parser.expectOperator("("); primaryError != nil {
				return nil, primaryError
			}

			argument, primaryError := parser.or()
			if primaryError != nil {
				return nil, primaryError
			}

			if primaryError := parser.expectOperator(")"); primaryError != nil {
				return nil, primaryError
			}

			if primaryError := want(argument, SortNumber, string(operator)); primaryError != nil {
				return nil, primaryError
			}

			return apply(operator, SortBoolean, argument), nil
		case parser.base.Binder():
			binder := &Expression{Kind: KindBinder, Sort: SortNumber}
			if parser.base == BaseString {
				binder.Sort = SortString
			}

			if parser.isOperator(".") {
				parser.next()

				property := parser.next()
				if property.text != "length" || parser.base != BaseString {
					return nil, fmt.Errorf("property %q is not allowed in a contract condition", property.text)
				}

				return apply(OperatorLength, SortNumber, binder), nil
			}

			if binder.Sort == SortString {
				return nil, fmt.Errorf("a string binder may only be used as %s.length", parser.base.Binder())
			}

			return binder, nil
		default:
			return nil, fmt.Errorf(
				"identifier %q is not allowed in a contract condition (only %q)",
				current.text,
				parser.base.Binder(),
			)
		}
	case tokenOperator:
		if current.text == "(" {
			expression, primaryError := parser.or()
			if primaryError != nil {
				return nil, primaryError
			}

			if primaryError := parser.expectOperator(")"); primaryError != nil {
				return nil, primaryError
			}

			return expression, nil
		}
	}

	if current.kind == tokenEnd {
		return nil, errors.New("unexpected end of condition")
	}

	return nil, fmt.Errorf("unexpected %q at offset %d", current.text, current.position)
}
