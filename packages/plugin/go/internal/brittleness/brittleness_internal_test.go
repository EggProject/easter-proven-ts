package main

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// proofScript is a proof with a limit: a half of a number that is not negative is not
// negative. Its text has a line break and a name of a constant, which a variant keeps.
const proofScript = `(set-option :rlimit %d)
(set-option :smt.random_seed 0)
(set-option :sat.random_seed 0)
(declare-const variable0 (_ FloatingPoint 11 53))
(declare-const variable1 String)
(assert (fp.geq variable0 (_ +zero 11 53)))
(assert (= variable1 "a
variable0 (""b"))
(assert (not (fp.geq (fp.div RNE variable0 ((_ to_fp 11 53) RNE 2.0)) (_ +zero 11 53))))
(check-sat)
(get-info :reason-unknown)
`

// oneStep is the least that a limit can be above the steps of a proof.
const oneStep = 1

// amplyLimited is a limit far above the steps of proofScript.
const amplyLimited = 100_000_000

// askedProof is the proof with a limit and the answer of z3.
func askedProof(test *testing.T, limit uint64) question {
	test.Helper()

	script := fmt.Sprintf(proofScript, limit)
	asked := question{script: script, first: ask(testenvironment.Z3(test), script)}

	if !asked.isProof(asked.first) || asked.limit() != limit {
		test.Fatalf("no proof with the limit %d: %+v", limit, asked.first)
	}

	return asked
}

// reported is what the program prints about questions, and whether one is brittle.
func reported(test *testing.T, asked question) (string, bool) {
	test.Helper()

	var output strings.Builder

	questions := []question{asked}
	none := cost{processor: settings.EmptyLength, memory: settings.EmptyLength}

	results := askVariants(testenvironment.Z3(test), questions)

	brittle, reportError := report(questions, results, costs{own: none, solver: none}, &output)
	if reportError != nil {
		test.Fatal(reportError)
	}

	return output.String(), brittle
}

// TestABrittleProofFails verifies that a proof whose steps nearly reach its limit fails, and
// that the same proof far below its limit does not.
func TestABrittleProofFails(test *testing.T) {
	test.Parallel()

	sound := askedProof(test, amplyLimited)
	if output, brittle := reported(test, sound); brittle || strings.Contains(output, "brittle") {
		test.Errorf("a proof far below its limit is reported:\n%s", output)
	}

	output, brittle := reported(test, askedProof(test, sound.first.steps+oneStep))
	if !brittle || !strings.Contains(output, "more than") {
		test.Errorf("a proof next to its limit is not reported:\n%s", output)
	}
}

// TestAVariantAsksTheSame verifies that a variant has the same proof and keeps a text, that
// each seed gives another variant, and that a seed always gives the same one.
func TestAVariantAsksTheSame(test *testing.T) {
	test.Parallel()

	asked := askedProof(test, amplyLimited)
	known := map[string]bool{asked.script: true}
	questions := askVariants(testenvironment.Z3(test), []question{asked})

	var seed uint64

	for _, given := range questions[settings.FirstElement].variants {
		seed++
		variant := asked.variant(seed)

		if known[variant] || variant != asked.variant(seed) {
			test.Errorf("the variant %d is no new one, or not always the same:\n%s", seed, variant)
		}

		known[variant] = true

		if !asked.isProof(given) || !strings.Contains(variant, "\"a\nvariable0 (\"\"b\"") {
			test.Errorf("the variant %d has no proof or another text: %+v\n%s", seed, given, variant)
		}
	}
}

// TestDefectsOfSteps verifies which steps of a question and its variants are a defect.
func TestDefectsOfSteps(test *testing.T) {
	test.Parallel()

	const limit, few, some, many, allButAll, tooMany = 1000, 10, 300, 700, 790, 801

	proofs := func(steps ...uint64) []answer {
		answers := make([]answer, len(steps))
		for index, taken := range steps {
			answers[index] = answer{status: unsatisfiable, steps: taken}
		}

		return answers
	}
	unknown := answer{status: "unknown", steps: limit}
	counterexample := answer{status: satisfiable, steps: few}

	cases := map[string]struct {
		defect  string
		answers []answer
	}{
		"steady":              {answers: proofs(many, allButAll), defect: ""},
		"varies far below":    {answers: proofs(few, few*few), defect: ""},
		"varies near":         {answers: proofs(some, many), defect: "its steps vary by 0.40"},
		"near the limit":      {answers: proofs(many, tooMany), defect: "takes 801 steps"},
		"one is lost":         {answers: append(proofs(few), unknown), defect: "1 of 1 variants find no proof"},
		"undecided":           {answers: []answer{unknown}, defect: ""},
		"counterexample":      {answers: []answer{counterexample}, defect: ""},
		"late counterexample": {answers: []answer{{status: satisfiable, steps: tooMany}}, defect: "takes 801 steps"},
	}
	for name, expected := range cases {
		current := measured{
			question: question{
				script: fmt.Sprintf(proofScript, limit), first: expected.answers[settings.FirstElement],
			},
			variants: expected.answers[settings.SecondArgument:],
		}
		defects := strings.Join(current.defects(), "\n")

		if (defects == "") != (expected.defect == "") || !strings.Contains(defects, expected.defect) {
			test.Errorf("%s: %q in place of %q", name, defects, expected.defect)
		}
	}
}

// TestTheReportTellsOurTimeFromThatOfZ3 verifies the line with the costs, and the one of each
// limit.
func TestTheReportTellsOurTimeFromThatOfZ3(test *testing.T) {
	test.Parallel()

	var output strings.Builder

	const limit, steps, megabytes = 1000, 10, 4

	asked := question{script: fmt.Sprintf(proofScript, limit), first: answer{status: unsatisfiable, steps: steps}}
	used := costs{
		own:    cost{processor: time.Second, memory: settings.BytesInMegabyte},
		solver: cost{processor: time.Minute, memory: megabytes * settings.BytesInMegabyte},
	}

	_, reportError := report([]question{asked}, []measured{{question: asked, variants: nil}}, used, &output)
	if reportError != nil {
		test.Fatal(reportError)
	}

	for _, expected := range []string{
		"own code 1.00 s, z3 60.00 s", "own code 1 MB, z3 4 MB",
		"limit 1000: 1 questions, 1 of them proofs, 0 undecided, 10 steps",
	} {
		if !strings.Contains(output.String(), expected) {
			test.Errorf("no %q in\n%s", expected, output.String())
		}
	}
}

// TestSpread verifies the mean and the standard deviation: every number is one from the mean.
func TestSpread(test *testing.T) {
	test.Parallel()

	const low, mean, high, deviation = 4, 5, 6, 1

	found := spreadOf([]float64{low, high, low, high})
	if math.Abs(found.mean-mean)+math.Abs(found.deviation-deviation) > settings.Zero {
		test.Errorf("%+v", found)
	}
}
