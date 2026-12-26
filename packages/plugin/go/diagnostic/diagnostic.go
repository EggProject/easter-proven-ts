// Package diagnostic is the registry of every diagnostic code the plugin emits and
// the formatting of their messages. README.md documents each code; a unit test
// fails when a code registered here is missing from it.
package diagnostic

import (
	"fmt"
	"strings"

	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Code is a plugin diagnostic code. Its numeric value is what the TypeScript
// diagnostic renderer prints after "TS"; the message always starts with the
// "CPnnn" spelling users search for.
type Code int32

// The codes the plugin emits. README.md documents each one.
const (
	MissingParameterType      Code = 1
	MissingReturnType         Code = 2
	ForeignContract           Code = 20
	Disproved                 Code = 100
	Unproven                  Code = 200
	UnsettledPromise          Code = 201
	InvalidContractDefinition Code = 300
	UsedAfterMove             Code = 401
	MovedBorrow               Code = 402
	SecondHolder              Code = 403
	MisplacedOwned            Code = 404
	Configuration             Code = 900
)

// Information describes a code for documentation and tests.
type Information struct {
	Summary string
	Code    Code
}

// All lists every code the plugin can emit.
func All() []Information {
	return []Information{
		{Code: MissingParameterType, Summary: "parameter has no explicit type annotation (rule 1)"},
		{Code: MissingReturnType, Summary: "function has no explicit return type annotation (rule 1)"},
		{Code: ForeignContract, Summary: "contract type declared outside " + settings.LibraryPackage + " (rule 2)"},
		{Code: Disproved, Summary: "contract disproved by z3, with a counterexample (rule 4)"},
		{
			Code: Unproven,
			Summary: "contract not proven: solver unknown, resource limit, unsupported construct, a file that is " +
				"not valid UTF-8, or a name in two spellings (rule 4)",
		},
		{
			Code: UnsettledPromise,
			Summary: "a warning, which does not fail the build: not proven that the program goes on after an " +
				"await, or after a yield or a return of an async generator, because it is not proven that the " +
				"awaited Promise settles",
		},
		{
			Code:    InvalidContractDefinition,
			Summary: "a contract in the library has a condition outside the whitelisted grammar",
		},
		{Code: UsedAfterMove, Summary: "a variable is used after its value was moved into an Owned parameter"},
		{Code: MovedBorrow, Summary: "a value the function does not own is moved into an Owned parameter"},
		{
			Code: SecondHolder,
			Summary: "a second live holder of a mutable object or array: a value the function borrows stored, " +
				"returned or lent together with a part of it, or a value used after a function that can run " +
				"later captured it",
		},
		{
			Code:    MisplacedOwned,
			Summary: "Owned is written somewhere other than the type annotation of a parameter",
		},
		{Code: Configuration, Summary: "a configuration, a library or a solver the proofs cannot rely on"},
	}
}

// String renders the code as CPnnn.
func (code Code) String() string { return fmt.Sprintf("CP%03d", int32(code)) }

// Severity is how ttsc treats a code: an error fails the build, a warning is
// only printed. Whether an awaited Promise settles is the one proof that may
// stay open, so its code is the only warning.
func (code Code) Severity() driver.Severity {
	if code == UnsettledPromise {
		return driver.SeverityWarning
	}

	return driver.SeverityError
}

// Message prefixes a message with its code.
func Message(code Code, text string) string { return "[" + code.String() + "] " + text }

// UnprovenReport describes every field a CP200 diagnostic must carry.
type UnprovenReport struct {
	Location   string
	Function   string
	Obligation string
	Condition  string
	Reason     string
	Suggestion string
	Candidate  string
	Hypotheses []string
}

// Format renders a CP200 message.
func (right *UnprovenReport) Format() string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "Contract not proven for %s.\n", obligationIn(right.Obligation, right.Function))
	fmt.Fprintf(&builder, "  at:          %s\n", right.Location)
	fmt.Fprintf(&builder, "  function:    %s\n", right.Function)
	fmt.Fprintf(&builder, "  obligation:  %s\n", right.Obligation)
	fmt.Fprintf(&builder, "  condition:   %s\n", right.Condition)
	fmt.Fprintf(&builder, "  hypotheses:  %s\n", hypotheses(right.Hypotheses))
	fmt.Fprintf(&builder, "  reason:      %s", right.Reason)

	if right.Candidate != "" {
		fmt.Fprintf(&builder, "\n  candidate:   %s", right.Candidate)
	}

	if right.Suggestion != "" {
		fmt.Fprintf(&builder, "\n  suggestion:  %s", right.Suggestion)
	}

	return Message(Unproven, builder.String())
}

// UnsettledReport describes a CP201 warning: the place at which the proof that
// the program goes on stops.
type UnsettledReport struct {
	Location string
	Function string
	// Place is the keyword that waits: "await", or "yield", "yield*" and
	// "return" of an async generator.
	Place string
	// Promise says what the place waits for: "the awaited Promise".
	Promise string
	// Awaited is the source text of the awaited expression.
	Awaited string
}

// Format renders a CP201 message. The awaited expression stands last, because
// its source text can have several lines.
func (right *UnsettledReport) Format() string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "Not proven that %s goes on after this %s.\n", right.Function, right.Place)
	fmt.Fprintf(&builder, "  at:        %s\n", right.Location)
	fmt.Fprintf(&builder, "  function:  %s\n", right.Function)
	fmt.Fprintf(
		&builder,
		"  reason:    the proof that the program goes on stops at this %s, because it is not proven that %s "+
			"settles; the build does not fail for this\n",
		right.Place,
		right.Promise,
	)
	fmt.Fprintf(&builder, "  awaited:   %s", right.Awaited)

	return Message(UnsettledPromise, builder.String())
}

// DisprovedReport describes a CP100 diagnostic.
type DisprovedReport struct {
	Location       string
	Function       string
	Obligation     string
	Condition      string
	Counterexample string
	Hypotheses     []string
}

// Format renders a CP100 message.
func (right *DisprovedReport) Format() string {
	var builder strings.Builder
	fmt.Fprintf(
		&builder,
		"Contract violated: %s can break %s.\n",
		obligationIn(right.Obligation, right.Function),
		right.Condition,
	)
	fmt.Fprintf(&builder, "  at:              %s\n", right.Location)
	fmt.Fprintf(&builder, "  hypotheses:      %s\n", hypotheses(right.Hypotheses))
	fmt.Fprintf(&builder, "  counterexample:  %s", right.Counterexample)

	return Message(Disproved, builder.String())
}

func hypotheses(stated []string) string {
	const noHypotheses = 0

	if len(stated) == noHypotheses {
		return "(none)"
	}

	return strings.Join(stated, "; ")
}

// WhenItReturns ends the obligation of a borrowed parameter when its
// function returns: "parameter item.price when it returns".
const WhenItReturns = " when it returns"

// WhenItAwaits ends the obligation of a borrowed parameter at an await of an
// async function, where its caller runs again: "parameter item.price when it
// awaits".
const WhenItAwaits = " when it awaits"

// obligationIn names an obligation with its function: "return value of f",
// "argument price of lineTotal in render", "parameter item of f when it
// returns", "parameter item of f when it awaits".
func obligationIn(obligation, function string) string {
	if strings.HasPrefix(obligation, "return value") {
		return obligation + " of " + function
	}

	for _, when := range []string{WhenItReturns, WhenItAwaits} {
		if parameter, found := strings.CutSuffix(obligation, when); found {
			return parameter + " of " + function + when
		}
	}

	return obligation + " in " + function
}

// OwnershipReport describes a CP401, CP402 or CP403 diagnostic: what happened
// to which value, where, in which function, and how to fix it.
type OwnershipReport struct {
	Headline   string
	Location   string
	Function   string
	Suggestion string
	Code       Code
}

// Format renders an ownership message.
func (right *OwnershipReport) Format() string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "%s.\n", right.Headline)
	fmt.Fprintf(&builder, "  at:          %s\n", right.Location)
	fmt.Fprintf(&builder, "  function:    %s\n", right.Function)
	fmt.Fprintf(&builder, "  suggestion:  %s", right.Suggestion)

	return Message(right.Code, builder.String())
}

// RepetitionReport describes a CP100 or a CP200 diagnostic about code that has to
// come to its end: the traversal of an iterable or a round of runForever.
type RepetitionReport struct {
	Location   string
	Function   string
	Repetition string
	// State is a state that the program reaches and never leaves; it is empty when
	// the end is only not proven.
	State string
	// MustWait says that the repetition is endless on purpose, and that the fault
	// is a round that lets no other code run.
	MustWait   bool
	Reason     string
	Suggestion string
}

// Code is CP100 for a repetition that provably never ends, and CP200 otherwise.
func (right *RepetitionReport) Code() Code {
	if right.State != "" {
		return Disproved
	}

	return Unproven
}

// Format renders the message.
func (right *RepetitionReport) Format() string {
	var builder strings.Builder

	headline := "End not proven for %s in %s.\n"

	switch {
	case right.MustWait && right.State != "":
		headline = "Endless without a wait: %s in %s lets no other code run.\n"
	case right.MustWait:
		headline = "Wait not proven: %s in %s may let no other code run.\n"
	case right.State != "":
		headline = "Endless: %s in %s never ends.\n"
	default:
	}

	fmt.Fprintf(&builder, headline, right.Repetition, right.Function)

	fmt.Fprintf(&builder, "  at:          %s\n", right.Location)
	fmt.Fprintf(&builder, "  function:    %s\n", right.Function)

	if right.State != "" {
		fmt.Fprintf(&builder, "  state:       %s\n", right.State)
	}

	fmt.Fprintf(&builder, "  reason:      %s\n", right.Reason)
	fmt.Fprintf(&builder, "  suggestion:  %s", right.Suggestion)

	return Message(right.Code(), builder.String())
}

// EndingReport describes a loop that never ends (CP100), or one whose end is not
// proven (CP200).
type EndingReport struct {
	Location string
	Function string
	// Loop names the kind of the loop: "while loop".
	Loop string
	// Reason says why the end is not proven.
	Reason string
	// Values are the values with which the loop never ends, or "" for a loop that
	// is endless with every value.
	Values     string
	Hypotheses []string
	// Waits says that the loop waits for something that nothing in it brings
	// closer, so that only a limit of the rounds ends it.
	Waits bool
}

// The texts of an EndingReport.
const (
	everyRunEnds = "that every run of the loop ends"
	boundedForm  = "limit the rounds, for example: for (let parts = 0; parts < 1000; parts++) { ... } " +
		"throw new Error(\"The work did not end within 1000 parts.\"); "
	provableForm = "let a number of the loop rise or fall in every round up to a fixed limit, or take an element " +
		"from a list in every round; "
	endlessOnPurpose = "work that is endless on purpose is written with " + settings.RunForever + " of " +
		settings.LibraryPackage
)

// Format renders a CP200 message.
func (right *EndingReport) Format() string {
	report := UnprovenReport{
		Location: right.Location, Function: right.Function, Obligation: endOf(right.Loop), Condition: everyRunEnds,
		Reason: right.Reason, Suggestion: right.suggestion(), Candidate: "", Hypotheses: right.Hypotheses,
	}

	return report.Format()
}

// FormatEndless renders a CP100 message.
func (right *EndingReport) FormatEndless() string {
	values := right.Values
	if values == "" {
		values = "every value"
	}

	report := DisprovedReport{
		Location: right.Location, Function: right.Function, Obligation: endOf(right.Loop), Condition: everyRunEnds,
		Counterexample: values + " => the loop never ends", Hypotheses: right.Hypotheses,
	}

	return report.Format() + "\n  suggestion:      " + right.suggestion()
}

// suggestion says how a loop is written whose end can be proven.
func (right *EndingReport) suggestion() string {
	if right.Waits {
		return boundedForm + endlessOnPurpose
	}

	return provableForm + endlessOnPurpose
}

// endOf names the obligation that a loop ends.
func endOf(loop string) string { return "end of the " + loop }
