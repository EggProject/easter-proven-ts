package smt

// Status is the outcome of a proof obligation.
type Status int

// The outcomes of a proof obligation.
const (
	Proved Status = iota
	Disproved
	Unknown
)

// Declaration declares a free constant.
type Declaration struct {
	Name string
	Sort Sort
}

// Observed is a term whose value the counterexample reports.
type Observed struct {
	Label string
	Term  Term
}

// Query asks whether Hypotheses imply Goal. The solver searches for a model
// of Hypotheses and not(Goal); such a model is a counterexample.
type Query struct {
	Declarations []Declaration
	Hypotheses   []Term
	Goal         Term
	Observe      []Observed
	// Limit is the resource limit of this query, or 0 for the one of the solver.
	Limit uint64
}

// Value is one entry of a counterexample.
type Value struct {
	Label string
	Text  string
}

// Result is the answer for one Query.
type Result struct {
	Reason string
	Model  []Value
	Status Status
}
