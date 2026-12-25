package analyze

import (
	"maps"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// An object of the standard library runs only code of the library, unless the
// project puts a function of its own in the place of one of its members: a
// class that extends Date overrides valueOf, an accessor is defined for an
// element of an array. Its type does not show that, so every function that can
// be in such a place counts wherever the library runs the members of an object.

// overrides reports whether a function written under a name can be in the place
// of a member of an object of the standard library that has a type.
func (analyzer *Analyzer) overrides(current *shimchecker.Type, name string) bool {
	open := []*shimchecker.Type{current}
	seen := map[*shimchecker.Type]bool{}

	for len(open) > settings.EmptyLength && len(seen) < settings.MaximumSearchedTypes {
		found := open[settings.FirstElement]
		open = open[singleArgument:]

		if seen[found] {
			continue
		}

		seen[found] = true

		if analyzer.overridesDirectly(found, name) {
			return true
		}

		open = append(open, analyzer.baseTypes(found)...)
	}

	return len(open) > settings.EmptyLength
}

func (analyzer *Analyzer) overridesDirectly(current *shimchecker.Type, name string) bool {
	switch {
	case current == nil:
		return true
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return false
	case current.Flags()&referenceFlags == noFlags:
		return false
	case current.Flags()&shimchecker.TypeFlagsObject == noFlags:
		return true
	case !analyzer.isArrayLike(current) && !inStandardLibrary(current.Symbol()):
		return false
	case name == anyName, strings.HasPrefix(name, symbolNameSign), analyzer.isArrayLike(current) && isNumbered(name):
		return true
	default:
		return isLibraryMember(analyzer.checker.GetPropertyOfType(current, name))
	}
}

// overridesByWrite reports whether a function assigned to a member can be in
// the place of a member the library runs. An element of an array is a value the
// library hands on, and never runs.
func (analyzer *Analyzer) overridesByWrite(target *shimast.Node, name string) bool {
	container := analyzer.checker.GetTypeAtLocation(target.Expression())
	if container != nil && analyzer.isArrayLike(container) && analyzer.isPosition(target, name) {
		return false
	}

	return analyzer.overrides(container, name)
}

// isPosition reports whether a member is accessed by a number.
func (analyzer *Analyzer) isPosition(target *shimast.Node, name string) bool {
	if name != anyName {
		return isNumbered(name)
	}

	if target.Kind != shimast.KindElementAccessExpression {
		return false
	}

	key := analyzer.checker.GetTypeAtLocation(target.AsElementAccessExpression().ArgumentExpression)

	return key != nil && key.Flags()&shimchecker.TypeFlagsNumberLike != noFlags
}

// isLibraryMember reports whether the library itself can use a member. A field
// that holds a function (onclick) is only run by an event.
func isLibraryMember(member *shimast.Symbol) bool {
	return member != nil && (member.Flags()&shimast.SymbolFlagsMethod != noFlags ||
		slices.ContainsFunc(member.Declarations(), func(declaration *shimast.Node) bool {
			return declaration.ModifierFlags()&shimast.ModifierFlagsReadonly != noFlags
		}))
}

// inStandardLibrary reports whether a symbol is declared only in the standard
// library.
func inStandardLibrary(symbol *shimast.Symbol) bool {
	return symbol != nil && len(symbol.Declarations()) > settings.EmptyLength &&
		all(symbol.Declarations(), func(declaration *shimast.Node) bool {
			return isStandardLibraryFile(sourceFileOf(declaration))
		})
}

// override adds a function that can be in the place of a member of an object
// of the standard library.
func (index *memberIndex) override(name string, member memberFunction) {
	if !slices.Contains(index.overriding[name], member) {
		index.overriding[name] = append(index.overriding[name], member)
	}
}

// collectOverride adds the functions a class puts in the place of members of
// the class of the library it extends. The methods of an array and of a
// promise that make a new one run its constructor.
func (analyzer *Analyzer) collectOverride(class *shimast.Node) {
	if class.Symbol() == nil || class.ClassLikeData().HeritageClauses == nil {
		return
	}

	declared := shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, class.Symbol())
	for _, member := range class.Members() {
		analyzer.collectOverridingMember(declared, member)
	}
}

func (analyzer *Analyzer) collectOverridingMember(class *shimchecker.Type, member *shimast.Node) {
	index := analyzer.effects.members
	if member.Kind == shimast.KindConstructor && member.Body() != nil && analyzer.makesOwnKind(class) {
		index.override(constructorMember, projectMember(member))
	}

	name, _ := analyzer.nameWrittenIn(member)
	if declaration, runs := analyzer.declaredFunction(member, name); runs && analyzer.overrides(class, name) {
		index.override(name, projectMember(declaration))
	}
}

// constructorMember is the name under which the constructor of a class stands
// that the library calls to make another object of the class.
const constructorMember = "constructor"

// makesOwnKind reports whether the library calls the constructor of a class
// for the result of a method: of an array or a buffer (slice), a promise (then)
// and a regular expression (exec).
func (analyzer *Analyzer) makesOwnKind(declared *shimchecker.Type) bool {
	return slices.ContainsFunc([]string{"slice", "then", "exec"}, func(method string) bool {
		return analyzer.overrides(declared, method)
	})
}

// collectAssignedMembers adds the functions that Object.assign copies into an
// object of the standard library, and those of a prototype it gets.
func (analyzer *Analyzer) collectAssignedMembers(node *shimast.Node) {
	name := writerName(calleeOf(node))
	if name != assignMethod && name != setPrototypeMethod || len(node.Arguments()) == settings.EmptyLength ||
		!analyzer.declaredInStandardLibrary(node) {
		return
	}

	target := analyzer.checker.GetTypeAtLocation(node.Arguments()[settings.FirstElement])
	if !analyzer.overrides(target, anyName) {
		return
	}

	for _, source := range node.Arguments()[singleArgument:] {
		if analyzer.hidesType(source) {
			analyzer.effects.members.override(anyName, unknownMember())
		} else {
			analyzer.collectCopiedMembers(target, analyzer.checker.GetTypeAtLocation(source))
		}
	}
}

// collectCopiedMembers adds the members of the project that an object of type
// source gives one of type target.
func (analyzer *Analyzer) collectCopiedMembers(target, source *shimchecker.Type) {
	for _, property := range shimchecker.Checker_getPropertiesOfType(analyzer.checker, source) {
		declaration := property.ValueDeclaration()
		if declaration != nil && !isStandardLibraryFile(sourceFileOf(declaration)) &&
			analyzer.overrides(target, property.Name()) {
			analyzer.effects.members.override(property.Name(), unknownMember())
		}
	}
}

// overridden is what the functions of the project that an object of the
// standard library can run under one of the names do not leave as it is; every
// name when there is none.
func (analyzer *Analyzer) overridden(names ...string) disturbance {
	index := analyzer.memberIndex()
	result := noDisturbance()

	for _, name := range slices.Sorted(maps.Keys(index.overriding)) {
		if len(names) == settings.EmptyLength || name == anyName || isNumbered(name) || slices.Contains(names, name) {
			disturbed := analyzer.disturbanceOfOverrides(name)
			result = result.joined(&disturbed)
		}
	}

	return result
}

func (analyzer *Analyzer) disturbanceOfOverrides(name string) disturbance {
	result := noDisturbance()

	for _, member := range analyzer.memberIndex().overriding[name] {
		disturbed, _ := analyzer.disturbanceOfMember(member)
		result = result.joined(&disturbed)
	}

	if name == constructorMember {
		// It writes the fields of the object it makes.
		result.receiver = noDisturbance().receiver
	}

	return result
}

// overriddenRuns reports whether one of these functions changes something.
func (analyzer *Analyzer) overriddenRuns(names []string) bool {
	disturbed := analyzer.overridden(names...)

	return !disturbed.changesNothing()
}

// toTextMethod is the method JSON.stringify runs of an object.
const toTextMethod = "toJSON"

// conversionMembers run when an object is converted to a number or a text.
func conversionMembers() []string {
	return []string{
		"valueOf", "toString", "toLocaleString", "toISOString", toTextMethod, "join", "name", "message",
		symbolNameSign + "toPrimitive", symbolNameSign + "toStringTag",
	}
}

// iterationMembers run when a value is iterated.
func iterationMembers() []string {
	return []string{symbolNameSign + "iterator", symbolNameSign + "asyncIterator", "next", "return", "length"}
}
