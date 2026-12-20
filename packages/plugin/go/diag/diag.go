// Package diag is the registry of every diagnostic code the plugin emits and
// the formatting of their messages. README.md documents each code; a unit test
// fails when a code registered here is missing from it.
package diag

import (
	"fmt"
	"strings"
)

// Code is a plugin diagnostic code. Its numeric value is what the TypeScript
// diagnostic renderer prints after "TS"; the message always starts with the
// "CPnnn" spelling users search for.
type Code int32

const (
	MissingParamType   Code = 1
	MissingReturnType  Code = 2
	ForeignContract    Code = 20
	Disproved          Code = 100
	Unproven           Code = 200
	InvalidContractDef Code = 300
	Configuration      Code = 900
)

// Info describes a code for documentation and tests.
type Info struct {
	Code    Code
	Summary string
}

// All lists every code the plugin can emit.
var All = []Info{
	{MissingParamType, "parameter has no explicit type annotation (rule 1)"},
	{MissingReturnType, "function has no explicit return type annotation (rule 1)"},
	{ForeignContract, "contract type declared outside @ts-contracts/types (rule 2)"},
	{Disproved, "contract disproved by z3, with a counterexample (rule 4)"},
	{Unproven, "contract not proven: solver unknown, resource limit, or unsupported construct (rule 4)"},
	{InvalidContractDef, "a contract in the library has a condition outside the whitelisted grammar"},
	{Configuration, "invalid plugin configuration or z3 solver unavailable"},
}

// String renders the code as CPnnn.
func (c Code) String() string { return fmt.Sprintf("CP%03d", int32(c)) }

// Message prefixes a message with its code.
func Message(c Code, text string) string { return "[" + c.String() + "] " + text }

// Unproven describes every field a CP200 diagnostic must carry.
type UnprovenReport struct {
	Location   string // file:line
	Function   string
	Obligation string // "return value" or "parameter x"
	Condition  string // "NonNegative (n >= 0)"
	Hypotheses []string
	Reason     string
	Suggestion string
	Candidate  string // optional: values the solver found, when they depend on unanalysed calls
}

// Format renders a CP200 message.
func (r UnprovenReport) Format() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Contract not proven for %s.\n", obligationIn(r.Obligation, r.Function))
	fmt.Fprintf(&b, "  at:          %s\n", r.Location)
	fmt.Fprintf(&b, "  function:    %s\n", r.Function)
	fmt.Fprintf(&b, "  obligation:  %s\n", r.Obligation)
	fmt.Fprintf(&b, "  condition:   %s\n", r.Condition)
	fmt.Fprintf(&b, "  hypotheses:  %s\n", hypotheses(r.Hypotheses))
	fmt.Fprintf(&b, "  reason:      %s", r.Reason)
	if r.Candidate != "" {
		fmt.Fprintf(&b, "\n  candidate:   %s", r.Candidate)
	}
	if r.Suggestion != "" {
		fmt.Fprintf(&b, "\n  suggestion:  %s", r.Suggestion)
	}
	return Message(Unproven, b.String())
}

// DisprovedReport describes a CP100 diagnostic.
type DisprovedReport struct {
	Location       string
	Function       string
	Obligation     string
	Condition      string
	Hypotheses     []string
	Counterexample string
}

// Format renders a CP100 message.
func (r DisprovedReport) Format() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Contract violated: %s can break %s.\n", obligationIn(r.Obligation, r.Function), r.Condition)
	fmt.Fprintf(&b, "  at:              %s\n", r.Location)
	fmt.Fprintf(&b, "  hypotheses:      %s\n", hypotheses(r.Hypotheses))
	fmt.Fprintf(&b, "  counterexample:  %s", r.Counterexample)
	return Message(Disproved, b.String())
}

func hypotheses(h []string) string {
	if len(h) == 0 {
		return "(none)"
	}
	return strings.Join(h, "; ")
}

// obligationIn names an obligation with its function: "return value of f",
// "argument price of lineTotal in render".
func obligationIn(obligation, function string) string {
	if obligation == "return value" {
		return obligation + " of " + function
	}
	return obligation + " in " + function
}
