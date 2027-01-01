package main

import (
	"cmp"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The beginnings of the commands of a script.
const (
	optionCommand  = "(set-option "
	declareCommand = "(declare-"
	assertCommand  = "(assert "
	checkCommand   = "(check-sat"
	limitOption    = "(set-option :rlimit "
	stepsCommand   = "(get-info :rlimit)\n"
	// stepsAnswer starts the answer to stepsCommand.
	stepsAnswer      = "(:rlimit "
	definitionPrefix = "(! "
)

// lineBreak ends a command.
const lineBreak = "\n"

// wordBits is the size of the numbers that are read.
const wordBits = 64

// The answers of z3.
const (
	satisfiable   = "sat"
	unsatisfiable = "unsat"
)

var (
	// seedPattern matches the option of a seed, with its name.
	seedPattern = regexp.MustCompile(`(\(set-option :\S+\.random_seed) \d+\)`)
	// namePattern matches a text, which stays as it is, or the number of a constant.
	namePattern = regexp.MustCompile(`"(?:[^"]|"")*"|\b` + settings.ConstantNamePrefix + `\d+`)
)

// answer is what z3 says to a script, and the steps it took.
type answer struct {
	status string
	steps  uint64
}

// noAnswer stands for the answer of z3 that wrote none.
const noAnswer = "no answer, as when z3 runs out of memory"

// readAnswer reads the output of z3 for a script with stepsCommand behind it. z3 that ran
// out of memory says nothing, which is no proof and has no steps.
func readAnswer(output string) answer {
	status, _, _ := strings.Cut(output, "\n")

	return answer{status: cmp.Or(status, noAnswer), steps: numberAfter(stepsAnswer, output)}
}

// numberAfter is the number between the last beginning in a text and the next parenthesis, or
// zero without one.
func numberAfter(beginning, text string) uint64 {
	_, after, _ := strings.Cut(text[max(strings.LastIndex(text, beginning), settings.StartOfText):], beginning)
	digits, _, _ := strings.Cut(after, settings.CloseParenthesis)

	number, parseError := strconv.ParseUint(digits, settings.DecimalBase, wordBits)
	if parseError != nil {
		return settings.EmptyLength
	}

	return number
}

// question is a script that the plugin gave z3.
type question struct {
	script string
	first  answer
}

// isProof reports whether z3 proved something: an invariant exists for a system of clauses,
// or the negated goal has no model.
func (asked *question) isProof(given answer) bool {
	if strings.Contains(asked.script, settings.HornOptions) {
		return given.status == satisfiable
	}

	return given.status == unsatisfiable
}

// limit is the limit of steps that the script sets.
func (asked *question) limit() uint64 { return numberAfter(limitOption, asked.script) }

// variant is the same question with other seeds, another order of the declarations and the
// assertions and other names of the constants, as an unrelated change of the program gives
// them. It does not ask for the values of a counterexample.
func (asked *question) variant(seed uint64) string {
	//nolint:gosec // the variants have to be the same in every run, and are no secret
	random := rand.New(rand.NewPCG(seed, seed))

	seeded := "$1 " + strconv.FormatUint(seed, settings.DecimalBase) + settings.CloseParenthesis

	var options, declarations, assertions, checks []string

	for _, command := range commands(asked.script) {
		switch {
		case strings.HasPrefix(command, optionCommand):
			options = append(options, seedPattern.ReplaceAllString(command, seeded))
		case strings.HasPrefix(command, declareCommand):
			declarations = append(declarations, command)
		case strings.HasPrefix(command, assertCommand):
			assertions = append(assertions, command)
		case strings.HasPrefix(command, checkCommand):
			checks = append(checks, command)
		default:
		}
	}

	random.Shuffle(len(declarations), func(first, second int) {
		declarations[first], declarations[second] = declarations[second], declarations[first]
	})

	// A part that is named in one assertion can be used only behind it.
	if !strings.Contains(asked.script, definitionPrefix) {
		random.Shuffle(len(assertions), func(first, second int) {
			assertions[first], assertions[second] = assertions[second], assertions[first]
		})
	}

	return renamed(strings.Join(slices.Concat(options, declarations, assertions, checks), ""), random)
}

// renamed gives every constant of a script the name of another one.
func renamed(script string, random *rand.Rand) string {
	var names []string

	for _, name := range namePattern.FindAllString(script, settings.EveryMatch) {
		if !strings.HasPrefix(name, settings.QuotationMark) && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}

	others := map[string]string{}
	for index, other := range random.Perm(len(names)) {
		others[names[index]] = names[other]
	}

	return namePattern.ReplaceAllStringFunc(script, func(found string) string {
		if other, isName := others[found]; isName {
			return other
		}

		return found
	})
}

// commands are the commands of a script, each with the line break behind it.
func commands(script string) []string {
	var found []string

	depth, start, isText := settings.EmptyLength, settings.StartOfText, false

	for index := range len(script) {
		switch character := script[index]; {
		case character == '"':
			isText = !isText
		case isText:
		case character == '(':
			depth++
		case character == ')':
			depth--
		case character == '\n' && depth == settings.EmptyLength:
			end := index + len(lineBreak)
			found = append(found, script[start:end])
			start = end
		default:
		}
	}

	return found
}
