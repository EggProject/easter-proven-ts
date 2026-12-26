package diagnostic

import (
	"fmt"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// RepetitionReport describes a CP100 or a CP200 diagnostic about code that has to
// come to its end: the traversal of an iterable or a round of runForever.
type RepetitionReport struct {
	Location   string
	Function   string
	Repetition string
	// State is a state that the program reaches and never leaves; it is empty when
	// the end is only not proven.
	State      string
	Reason     string
	Suggestion string
	// MustWait says that the repetition is endless on purpose, and that the fault
	// is a round that lets no other code run.
	MustWait bool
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

	builder.WriteString(place(right.Location, right.Function))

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
