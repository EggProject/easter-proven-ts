package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// endAnswers is what the proof that every loop, recursion and traversal ends remembers of
// the program, so that no question is answered twice in one run.
type endAnswers struct {
	// sharing follows where the values from outside of the program come from (givenFlow).
	sharing *programFlow
	// published are the values that code outside of the program can have (canPublish).
	published *publishedValues
	// givenNames are the names under which modules give what they declare to other code.
	givenNames *moduleNames
	// growths remembers what the code of each loop can make larger (growthIn).
	growths map[*shimast.Node]*growth
	// otherGrowths is the same without what functions from outside do (growthWithoutGiven).
	otherGrowths map[*shimast.Node]*growth
	// uses remembers for each file where its variables are named (usesOf).
	uses map[*shimast.SourceFile]map[*shimast.Symbol][]*shimast.Node
	// pageWriting are the functions that change only what the platform keeps, nil until they are asked
	// for (changesPage).
	pageWriting map[string]endingFunction
	// accessors are the places that give a member code of its own, by its name, once
	// read.
	accessors map[string][]memberCode
	// hiding says for a class whether other code can get one of its objects (hidesObjects).
	hiding map[*shimast.Node]bool
	// givenGlobals says for an object of the library whether the program can replace it
	// (givesGlobal).
	givenGlobals map[string]bool
	// givenModules are the answers of isGivenModule.
	givenModules map[*shimast.Symbol]bool
	// listOperations are the places that replace an operation of a list, once
	// searched (searchListReplacements).
	listOperations *listReplacements
	// guards are the checks that keep code from outside of the program from making a
	// loop endless.
	guards *sizeGuards
	// endingLoops says for a loop of a generator, and for one whose elements may have no
	// end, whether a value of its own ends it (noteEnd).
	endingLoops map[*shimast.Node]bool
	// functionMentions are the functions that code can run without naming them.
	functionMentions *functionMentions
	// recursion proves that the calls of the project end.
	recursion *recursionProof
	// places finds the edges of its call graph by the place of the call.
	places *runIndex
	// structures proves that a walk along the parts of a value ends.
	structures *structures
	// declaredMembers are the names that a proof asked for, and whether the program declares a
	// member with them.
	declaredMembers map[string]bool
	// assigned says whether code assigns a variable after its declaration (isAssignedAnywhere).
	assigned map[*shimast.Symbol]bool
	// namings are the places that name something in the whole project (placesNaming).
	namings *namings
	// earlyRuns says for a code when it first runs the codes inside of it (readsEarly).
	earlyRuns map[*shimast.Node]firstRuns
	// typeTested says of a variable whether typeof stands in front of its name (standsBehindTypeOf).
	typeTested map[*shimast.Symbol]bool
	// excludedNames are the places of the other files with code, by their text (placesNamed).
	excludedNames *namings
	// placesOfText are the answers of placesNamed.
	placesOfText map[string][]*shimast.Node
	// keptCode are the answers of keepsCode, atPlaces those of runsAtPlace, and variables those of
	// namedVariable.
	keptCode  map[*shimast.Node]bool
	atPlaces  map[*shimast.Node]placeAnswer
	variables map[*shimast.Node]*shimast.Symbol
	// bounds says for a write at an index whether it adds no element (staysInBounds).
	bounds map[*shimast.Node]bool
}

// newEndAnswers are the answers before the first question.
func newEndAnswers() endAnswers {
	return endAnswers{
		sharing:          nil,
		published:        nil,
		givenNames:       nil,
		growths:          map[*shimast.Node]*growth{},
		otherGrowths:     map[*shimast.Node]*growth{},
		uses:             map[*shimast.SourceFile]map[*shimast.Symbol][]*shimast.Node{},
		pageWriting:      nil,
		accessors:        nil,
		hiding:           map[*shimast.Node]bool{},
		givenGlobals:     map[string]bool{},
		givenModules:     map[*shimast.Symbol]bool{},
		earlyRuns:        map[*shimast.Node]firstRuns{},
		listOperations:   nil,
		guards:           newSizeGuards(),
		endingLoops:      map[*shimast.Node]bool{},
		functionMentions: nil,
		recursion:        nil,
		places:           nil,
		structures:       nil,
		declaredMembers:  map[string]bool{},
		assigned:         map[*shimast.Symbol]bool{},
		namings:          nil,
		typeTested:       map[*shimast.Symbol]bool{},
		excludedNames:    nil,
		placesOfText:     map[string][]*shimast.Node{},
		keptCode:         map[*shimast.Node]bool{},
		atPlaces:         map[*shimast.Node]placeAnswer{},
		variables:        map[*shimast.Node]*shimast.Symbol{},
		bounds:           map[*shimast.Node]bool{},
	}
}
