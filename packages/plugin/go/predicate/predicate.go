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
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Base is the runtime base type of a contract.
type Base int

// The base types a contract can restrict.
const (
	BaseNumber Base = iota
	BaseString
)

const (
	trueKeyword  = "true"
	falseKeyword = "false"
	numberName   = "number"
	stringName   = "string"
)

func (base Base) String() string {
	if base == BaseString {
		return stringName
	}

	return numberName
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

// The sorts of predicate subexpressions.
const (
	SortNumber Sort = iota
	SortBoolean
	SortString
)

// Operator enumerates the whitelisted operators and calls.
type Operator string

// The whitelisted operators and calls.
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

// Expression is a node of the predicate syntax tree.
type Expression struct {
	Operator  Operator
	Token     string
	Arguments []*Expression
	Kind      ExpressionKind
	Number    float64
	Sort      Sort
	Boolean   bool
}

// ExpressionKind discriminates Expression.
type ExpressionKind int

// The kinds of Expression.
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

// ConditionError reports a contract condition outside the whitelisted grammar.
type ConditionError struct {
	Message string
}

func (conditionError *ConditionError) Error() string { return conditionError.Message }

// Parse parses and type-checks source as a condition over base. The result
// is always boolean-sorted.
func Parse(source string, base Base) (*Predicate, error) {
	tokens, parseError := tokenize(source)
	if parseError != nil {
		return nil, parseError
	}

	parser := &parser{tokens: tokens, index: 0, base: base}

	expression, parseError := parser.or()
	if parseError != nil {
		return nil, parseError
	}

	if parser.peek().kind != tokenEnd {
		return nil, unexpected(parser.peek())
	}

	if expression.Sort != SortBoolean {
		return nil, &ConditionError{Message: "condition must be boolean"}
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

func operators() []string {
	return []string{"===", "!==", "<=", ">=", "&&", "||", "<", ">", "!", "+", "-", "*", "/", "(", ")", "."}
}

func isSpace(character byte) bool {
	return character == ' ' || character == '\t' || character == '\n' || character == '\r'
}

func isDigit(character byte) bool { return character >= '0' && character <= '9' }

func isNumberPart(character byte) bool { return isDigit(character) || character == '.' }

func isIdentifierStart(character byte) bool {
	return character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character == '_'
}

func isIdentifierPart(character byte) bool { return isIdentifierStart(character) || isDigit(character) }

// scanWhile returns the index of the first character from start on that
// does not satisfy accepts.
func scanWhile(source string, start int, accepts func(character byte) bool) int {
	end := start
	for end < len(source) && accepts(source[end]) {
		end++
	}

	return end
}

func operatorAt(source string, index int) (string, bool) {
	for _, operator := range operators() {
		if strings.HasPrefix(source[index:], operator) {
			return operator, true
		}
	}

	return "", false
}

func tokenize(source string) ([]token, error) {
	var tokens []token

	index := 0
	for index < len(source) {
		character := source[index]
		switch {
		case isSpace(character):
			index++
		case isDigit(character):
			end := scanWhile(source, index, isNumberPart)
			tokens = append(tokens, token{kind: tokenNumber, text: source[index:end], position: index})
			index = end
		case isIdentifierStart(character):
			end := scanWhile(source, index, isIdentifierPart)
			tokens = append(tokens, token{kind: tokenIdentifier, text: source[index:end], position: index})
			index = end
		default:
			operator, found := operatorAt(source, index)
			if !found {
				return nil, &ConditionError{Message: fmt.Sprintf(
					"character %q at offset %d is not allowed in a contract condition",
					character,
					index,
				)}
			}

			tokens = append(tokens, token{kind: tokenOperator, text: operator, position: index})
			index += len(operator)
		}
	}

	return append(tokens, token{kind: tokenEnd, text: "", position: len(source)}), nil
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
		return &ConditionError{Message: fmt.Sprintf(
			"expected %q at offset %d, found %q",
			text,
			parser.peek().position,
			parser.peek().text,
		)}
	}

	parser.index++

	return nil
}

func unexpected(current token) error {
	return &ConditionError{Message: fmt.Sprintf("unexpected %q at offset %d", current.text, current.position)}
}

func apply(operator Operator, sort Sort, arguments ...*Expression) *Expression {
	return &Expression{
		Kind:      KindApply,
		Operator:  operator,
		Sort:      sort,
		Arguments: arguments,
		Token:     "",
		Number:    0,
		Boolean:   false,
	}
}

func numberLiteral(number float64, text string) *Expression {
	return &Expression{
		Kind:      KindNumber,
		Operator:  "",
		Sort:      SortNumber,
		Arguments: nil,
		Token:     text,
		Number:    number,
		Boolean:   false,
	}
}

func booleanLiteral(truth bool) *Expression {
	return &Expression{
		Kind:      KindBoolean,
		Operator:  "",
		Sort:      SortBoolean,
		Arguments: nil,
		Token:     "",
		Number:    0,
		Boolean:   truth,
	}
}

func binderOf(sort Sort) *Expression {
	return &Expression{
		Kind:      KindBinder,
		Operator:  "",
		Sort:      sort,
		Arguments: nil,
		Token:     "",
		Number:    0,
		Boolean:   false,
	}
}

func want(expression *Expression, sort Sort, what string) error {
	if expression.Sort != sort {
		return &ConditionError{Message: fmt.Sprintf("%s expects a %s operand", what, sortName(sort))}
	}

	return nil
}

// wantBoth checks the sort of both operands of a binary operator.
func wantBoth(left, right *Expression, sort Sort, what string) error {
	leftError := want(left, sort, what)
	if leftError != nil {
		return leftError
	}

	return want(right, sort, what)
}

func sortName(sort Sort) string {
	switch sort {
	case SortBoolean:
		return "boolean"
	case SortString:
		return stringName
	case SortNumber:
		return numberName
	}

	return numberName
}

// binaryLevel parses one left-associative level of binary operators: operand
// (operator operand)*, where every operand has the sort operandSort and the
// result has the sort resultSort.
func (parser *parser) binaryLevel(
	operand func() (*Expression, error),
	operatorTexts []string,
	operandSort, resultSort Sort,
) (*Expression, error) {
	left, levelError := operand()
	if levelError != nil {
		return nil, levelError
	}

	for {
		operator, found := parser.oneOf(operatorTexts)
		if !found {
			return left, nil
		}

		parser.next()

		right, rightError := operand()
		if rightError != nil {
			return nil, rightError
		}

		sortError := wantBoth(left, right, operandSort, operator)
		if sortError != nil {
			return nil, sortError
		}

		left = apply(Operator(operator), resultSort, left, right)
	}
}

// oneOf returns the operator among texts that the next token is.
func (parser *parser) oneOf(texts []string) (string, bool) {
	for _, text := range texts {
		if parser.isOperator(text) {
			return text, true
		}
	}

	return "", false
}

func (parser *parser) or() (*Expression, error) {
	return parser.binaryLevel(parser.and, []string{string(OperatorOr)}, SortBoolean, SortBoolean)
}

func (parser *parser) and() (*Expression, error) {
	return parser.binaryLevel(parser.not, []string{string(OperatorAnd)}, SortBoolean, SortBoolean)
}

func (parser *parser) not() (*Expression, error) {
	if !parser.isOperator("!") {
		return parser.compare()
	}

	parser.next()

	expression, notError := parser.not()
	if notError != nil {
		return nil, notError
	}

	sortError := want(expression, SortBoolean, "!")
	if sortError != nil {
		return nil, sortError
	}

	return apply(OperatorNot, SortBoolean, expression), nil
}

func (parser *parser) compare() (*Expression, error) {
	left, compareError := parser.additive()
	if compareError != nil {
		return nil, compareError
	}

	operator, found := parser.oneOf([]string{
		string(OperatorEqual), string(OperatorNotEqual), string(OperatorLessOrEqual),
		string(OperatorGreaterOrEqual), string(OperatorLessThan), string(OperatorGreaterThan),
	})
	if !found {
		return left, nil
	}

	parser.next()

	right, rightError := parser.additive()
	if rightError != nil {
		return nil, rightError
	}

	sortError := wantBoth(left, right, SortNumber, operator)
	if sortError != nil {
		return nil, sortError
	}

	return apply(Operator(operator), SortBoolean, left, right), nil
}

func (parser *parser) additive() (*Expression, error) {
	return parser.binaryLevel(
		parser.multiplicative,
		[]string{string(OperatorAdd), string(OperatorSubtract)},
		SortNumber,
		SortNumber,
	)
}

func (parser *parser) multiplicative() (*Expression, error) {
	return parser.binaryLevel(
		parser.unary,
		[]string{string(OperatorMultiply), string(OperatorDivide)},
		SortNumber,
		SortNumber,
	)
}

func (parser *parser) unary() (*Expression, error) {
	if !parser.isOperator("-") {
		return parser.primary()
	}

	parser.next()

	expression, unaryError := parser.unary()
	if unaryError != nil {
		return nil, unaryError
	}

	sortError := want(expression, SortNumber, "unary -")
	if sortError != nil {
		return nil, sortError
	}

	return apply(OperatorNegate, SortNumber, expression), nil
}

func (parser *parser) primary() (*Expression, error) {
	current := parser.next()
	switch current.kind {
	case tokenNumber:
		return parseNumber(current)
	case tokenIdentifier:
		return parser.identifier(current)
	case tokenOperator:
		if current.text == "(" {
			return parser.parenthesized()
		}
	case tokenEnd:
		return nil, &ConditionError{Message: "unexpected end of condition"}
	}

	return nil, unexpected(current)
}

func parseNumber(current token) (*Expression, error) {
	malformed := &ConditionError{Message: fmt.Sprintf("malformed number %q", current.text)}
	if strings.Count(current.text, ".") > 1 || strings.HasSuffix(current.text, ".") {
		return nil, malformed
	}

	number, parseError := strconv.ParseFloat(current.text, 64)
	if parseError != nil || math.IsInf(number, 0) {
		return nil, malformed
	}

	return numberLiteral(number, current.text), nil
}

func (parser *parser) identifier(current token) (*Expression, error) {
	switch current.text {
	case trueKeyword, falseKeyword:
		return booleanLiteral(current.text == trueKeyword), nil
	case "Number":
		return parser.numberCall()
	case parser.base.Binder():
		return parser.binder()
	}

	return nil, &ConditionError{Message: fmt.Sprintf(
		"identifier %q is not allowed in a contract condition (only %q)",
		current.text,
		parser.base.Binder(),
	)}
}

// numberCall parses Number.isInteger(...) or Number.isFinite(...).
func (parser *parser) numberCall() (*Expression, error) {
	dotError := parser.expectOperator(".")
	if dotError != nil {
		return nil, dotError
	}

	functionName := parser.next()

	functions := map[string]Operator{"isInteger": OperatorIsInteger, "isFinite": OperatorIsFinite}

	operator, found := functions[functionName.text]
	if !found {
		return nil, &ConditionError{Message: fmt.Sprintf(
			"Number.%s is not allowed in a contract condition",
			functionName.text,
		)}
	}

	openError := parser.expectOperator("(")
	if openError != nil {
		return nil, openError
	}

	argument, argumentError := parser.or()
	if argumentError != nil {
		return nil, argumentError
	}

	closeError := parser.expectOperator(")")
	if closeError != nil {
		return nil, closeError
	}

	sortError := want(argument, SortNumber, string(operator))
	if sortError != nil {
		return nil, sortError
	}

	return apply(operator, SortBoolean, argument), nil
}

// binder parses the binder alone (number contracts) or binder.length
// (string contracts).
func (parser *parser) binder() (*Expression, error) {
	if !parser.isOperator(".") {
		if parser.base == BaseString {
			return nil, &ConditionError{Message: fmt.Sprintf(
				"a string binder may only be used as %s.length",
				parser.base.Binder(),
			)}
		}

		return binderOf(SortNumber), nil
	}

	parser.next()

	property := parser.next()
	if property.text != "length" || parser.base != BaseString {
		return nil, &ConditionError{Message: fmt.Sprintf(
			"property %q is not allowed in a contract condition",
			property.text,
		)}
	}

	return apply(OperatorLength, SortNumber, binderOf(SortString)), nil
}

func (parser *parser) parenthesized() (*Expression, error) {
	expression, expressionError := parser.or()
	if expressionError != nil {
		return nil, expressionError
	}

	closeError := parser.expectOperator(")")
	if closeError != nil {
		return nil, closeError
	}

	return expression, nil
}
