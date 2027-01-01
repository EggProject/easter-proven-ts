package diagnostic

import (
	"fmt"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// chainArrow stands between two functions of a chain of calls.
const chainArrow = " -> "

// RecursionReport describes functions that can call themselves again and again:
// a CP100 with the arguments that repeat for ever, or a CP200 without them.
type RecursionReport struct {
	Location string
	Function string
	// Repeated are the arguments with which every call of the chain is made again, or "" when the
	// function has none.
	Repeated string
	// Structure is what keeps a walk along the parts of a value from being proven, or ""
	// when the recursion is none.
	Structure string
	// Chain are the functions from the first one back to itself.
	Chain []string
	// IsEndless says that the recursion provably never ends.
	IsEndless bool
}

// Format renders the message.
func (right *RecursionReport) Format() string {
	var builder strings.Builder

	chain := strings.Join(right.Chain, chainArrow)

	if right.IsEndless {
		fmt.Fprintf(&builder, "Endless recursion: %s calls itself again with the same arguments.\n", chain)
		fmt.Fprintf(&builder, "  at:              %s\n", right.Location)
		fmt.Fprintf(&builder, "  function:        %s\n", right.Function)

		if right.Repeated != "" {
			fmt.Fprintf(&builder, "  counterexample:  %s\n", right.Repeated)
		}

		fmt.Fprintf(
			&builder,
			"  suggestion:      let an argument fall in every call and stop below a limit; %s",
			endlessOnPurpose,
		)

		return Message(Disproved, builder.String())
	}

	fmt.Fprintf(&builder, "End not proven for the recursion %s.\n", chain)
	fmt.Fprintf(&builder, "  at:          %s\n", right.Location)
	fmt.Fprintf(&builder, "  function:    %s\n", right.Function)
	builder.WriteString(
		"  reason:      no parameter that is a number or a list is proven to fall, or to rise to a limit, " +
			"over every chain of these calls\n",
	)

	if right.Structure != "" {
		fmt.Fprintf(&builder, "  structure:   the calls walk along the parts of a value, but %s\n", right.Structure)
	}

	fmt.Fprintf(
		&builder,
		"  suggestion:  let a parameter fall in every call and stop below a limit, for example count - 1 with "+
			"count: PositiveOrZeroInteger; %s",
		endlessOnPurpose,
	)

	return Message(Unproven, builder.String())
}

// UndecidedCallReport describes a call whose target, or whose end, is not known.
type UndecidedCallReport struct {
	Location string
	Function string
	Call     string
	Reason   string
	// Waiting says that the call waits for the analysis of packages.
	Waiting bool
}

// Format renders the message.
func (right *UndecidedCallReport) Format() string {
	var builder strings.Builder

	suggestion := "call a function that the project declares, so that its end can be proven"
	if right.Waiting {
		suggestion = "the plugin does not read the code of packages and of the platform yet " +
			"(" + settings.PackagesIssueAddress + ")"
	}

	fmt.Fprintf(&builder, "End not proven for %s in %s.\n", right.Call, right.Function)
	fmt.Fprintf(&builder, "  at:          %s\n", right.Location)
	fmt.Fprintf(&builder, "  function:    %s\n", right.Function)
	fmt.Fprintf(&builder, "  reason:      %s\n", right.Reason)
	fmt.Fprintf(&builder, "  suggestion:  %s; %s", suggestion, endlessOnPurpose)

	return Message(Unproven, builder.String())
}
