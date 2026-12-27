package analyze

import (
	"math"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// typeQuestion asks for the type through which something can be written that a
// name of the project stands for.
type typeQuestion struct {
	symbol *shimast.Symbol
	about  questionedPart
}

// questionedPart is what a typeQuestion asks for.
type questionedPart int

const (
	// variableValue is the value of a variable or a parameter.
	variableValue questionedPart = iota
	// memberValue is the value of a field.
	memberValue
	// constantElements are the elements of the array literal of a constant.
	constantElements
	// constantSteps are what a loop gets from the list of a constant.
	constantSteps
)

// typeAnswer is the type found for a question, or nil.
type typeAnswer struct {
	declared *shape
	// dependsOn is the depth of the outermost question the answer was found
	// without an answer for, or settled.
	dependsOn int
}

// outermostQuestion is the depth of a question that no other one asked.
const outermostQuestion = 0

// settled is the dependsOn of an answer that is final.
const settled = math.MaxInt

// typeAnswers remembers the types found. A value can be made from itself:
// class Node { first = this.second; second = this.first; }. Such a question has
// no type while its own answer is looked for. What was found from that is not
// final for the questions inside of the cycle: it is forgotten when the
// outermost question of the cycle has its answer.
type typeAnswers struct {
	known map[typeQuestion]*typeAnswer
	// waiting are the questions with an answer that depends on an open one.
	waiting []typeQuestion
	// depth is the number of open questions.
	depth int
	// dependsOn is that of everything found since the innermost open question
	// was asked.
	dependsOn int
}

func newTypeAnswers() *typeAnswers {
	return &typeAnswers{
		known: map[typeQuestion]*typeAnswer{}, waiting: nil, depth: outermostQuestion, dependsOn: settled,
	}
}

// answer is the known type for a question, or the one that find gives.
func (answers *typeAnswers) answer(question typeQuestion, find func() *shape) *shape {
	if known := answers.known[question]; known != nil {
		answers.dependsOn = min(answers.dependsOn, known.dependsOn)

		return known.declared
	}

	current := &typeAnswer{declared: nil, dependsOn: answers.depth}
	answers.known[question] = current
	around, alreadyWaiting := answers.dependsOn, len(answers.waiting)

	answers.depth++
	answers.dependsOn = settled
	current.declared = find()
	answers.depth--

	if answers.dependsOn < answers.depth {
		answers.waiting = append(answers.waiting, question)
		answers.waitFor(answers.dependsOn, alreadyWaiting)
	} else {
		answers.forget(alreadyWaiting)

		current.dependsOn = settled
	}

	answers.dependsOn = min(around, current.dependsOn)

	return current.declared
}

// waitFor lets the answers since a place in waiting wait for a question further
// out: the one they waited for has no final answer itself.
func (answers *typeAnswers) waitFor(depth, since int) {
	for _, question := range answers.waiting[since:] {
		known := answers.known[question]
		known.dependsOn = min(known.dependsOn, depth)
	}
}

// forget drops the answers that waited for the question that is answered now.
func (answers *typeAnswers) forget(alreadyWaiting int) {
	for _, question := range answers.waiting[alreadyWaiting:] {
		delete(answers.known, question)
	}

	answers.waiting = answers.waiting[:alreadyWaiting]
}
