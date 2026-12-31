package analyze

import (
	"slices"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// A getter gives what it works out from other fields and variables: after item.cost = -1, the
// getter { return this.cost } gives -1 under its own name, although nobody wrote that name.

// getterReads is what the getters under a name read.
type getterReads struct {
	// names are the members and the variables that they name.
	names map[string]bool
	// isUnseen is set when they read more than they name: they call a function, read an
	// element, go through a list, or nobody knows them.
	isUnseen bool
}

// readsOfGetters is what the getters read that can stand behind a name.
func (analyzer *Analyzer) readsOfGetters(name string) *getterReads {
	known, found := analyzer.getterReads[name]
	if !found {
		known = analyzer.readsOf(analyzer.memberIndex().under(memberKey{name: name, kind: getterMember}))
		analyzer.getterReads[name] = known
	}

	return known
}

// isReadByGetter reports whether a getter of the project can read a variable.
func (analyzer *Analyzer) isReadByGetter(variable string) bool {
	if analyzer.everyGetterReads == nil {
		analyzer.everyGetterReads = analyzer.readsOf(analyzer.memberIndex().kinds[getterMember])
	}

	return analyzer.everyGetterReads.isUnseen || analyzer.everyGetterReads.names[variable]
}

// readsOf is what some getters read together, with every getter that they read.
func (analyzer *Analyzer) readsOf(getters []memberFunction) *getterReads {
	reads := &getterReads{names: map[string]bool{}, isUnseen: false}
	waiting := slices.Clone(getters)

	for index := settings.FirstElement; index < len(waiting) && !reads.isUnseen; index++ {
		waiting = append(waiting, analyzer.addGetter(reads, &waiting[index])...)
	}

	return reads
}

// addGetter adds what a getter reads, and gives the getters that it reads. The value that a
// trap of a Proxy gives counts through the trap (memberFunction.given).
func (analyzer *Analyzer) addGetter(reads *getterReads, getter *memberFunction) []memberFunction {
	switch {
	case getter.declaration != nil && getter.declaration.Body() != nil:
		return analyzer.addReads(reads, getter.declaration.Body())
	case !getter.given:
		reads.isUnseen = true
	default:
	}

	return nil
}

// addReads adds what the body of a getter reads, and gives the getters that can stand behind
// a name that no body before it had: this.total, or a name of globalThis.
func (analyzer *Analyzer) addReads(reads *getterReads, body *shimast.Node) []memberFunction {
	var further []memberFunction

	visitAll(body, func(node *shimast.Node) {
		isName := node.Kind == shimast.KindIdentifier || node.Kind == shimast.KindPrivateIdentifier

		switch {
		case !isName:
			reads.isUnseen = reads.isUnseen || analyzer.readsMore(node)
		case !reads.names[node.Text()]:
			reads.names[node.Text()] = true
			further = append(further,
				analyzer.memberIndex().under(memberKey{name: node.Text(), kind: getterMember})...)
		default:
		}
	})

	return further
}

// readsMore reports whether a node in a getter can read what the getter does not name.
func (analyzer *Analyzer) readsMore(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindCallExpression, shimast.KindNewExpression, shimast.KindTaggedTemplateExpression,
		shimast.KindElementAccessExpression, shimast.KindObjectBindingPattern, shimast.KindArrayBindingPattern,
		shimast.KindSpreadAssignment, shimast.KindForInStatement:
		return true
	case shimast.KindPropertyAccessExpression:
		return false
	default:
		return isAssignedTarget(node) || slices.ContainsFunc(analyzer.implicitRuns(node), func(run implicitRun) bool {
			return run.act != converts || analyzer.canBeObject(run.value)
		})
	}
}

// changesGetter reports whether a write of a field, of a variable or of an array can change what
// a getter under a name gives.
func (analyzer *Analyzer) changesGetter(name string, change *epochChange) bool {
	reads := analyzer.readsOfGetters(name)

	switch {
	case reads.isUnseen:
		return true
	case change.write != nil:
		return reads.names[change.write.name]
	default:
		return reads.names[lengthProperty]
	}
}
