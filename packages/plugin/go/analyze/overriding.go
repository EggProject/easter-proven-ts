package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A call goes to the method of the class that an object is of, and is proven with the type that the
// object has where the call stands. So a member of a class keeps what each type that the class
// extends or implements says about it, and an implementation what each of its overloads says.
// TypeScript compares them without the conditions.

// proveHeritage checks the members of a class against the types that it extends and implements.
func (analyzer *Analyzer) proveHeritage(file *shimast.SourceFile, class *shimast.Node) {
	prover := analyzer.newProver(file, "class "+functionName(class), class)

	own := analyzer.privateClassShape(class)
	for _, base := range basesOf(class) {
		prover.obligateMembers(own, analyzer.shapeOf(base), class)
	}

	prover.obligateStatics(class)
	prover.obligateMergedMembers(class)
	analyzer.finish(prover)
}

// basesOf are the types that a class extends and implements.
func basesOf(class *shimast.Node) []*shimast.Node {
	var bases []*shimast.Node

	if clauses := class.ClassLikeData().HeritageClauses; clauses != nil {
		for _, clause := range clauses.Nodes {
			bases = append(bases, clause.AsHeritageClause().Types.Nodes...)
		}
	}

	return bases
}

// obligateMembers records for each function in a type that the member of the class under its name
// fulfils it.
func (prover *prover) obligateMembers(own, base *shape, class *shimast.Node) {
	for _, asked := range base.fields {
		given, found := own.field(asked.name)
		if !found || given.shape.signature != nil && given.shape.signature == asked.shape.signature {
			// An inherited method is proven where it stands.
			continue
		}

		comparison := prover.analyzer.newFunctionComparison()
		if gap := comparison.functionGap(given.shape, asked.shape); gap != "" {
			prover.obligateHeritage(memberNamed(prover.analyzer, class, asked.name), asked,
				gap+" of "+asked.name+" does not keep the conditions of "+base.name)
		}
	}
}

// obligateStatics is obligateMembers for the static members of a class and of the one it extends.
func (prover *prover) obligateStatics(class *shimast.Node) {
	analyzer := prover.analyzer

	extended := extendedBy(class)
	if extended == nil {
		return
	}

	if extended.Kind != shimast.KindNullKeyword {
		prover.obligateTypedCallee(class, extended)
	}

	given := analyzer.staticFields(analyzer.shownFunction(class))
	base := analyzer.shownFunctions(analyzer.checker.GetTypeAtLocation(extended))

	for _, asked := range analyzer.staticFields(base) {
		own := fieldNamed(given, asked.name)
		if own == nil {
			continue
		}

		if gap := analyzer.newFunctionComparison().staticGap(own, asked); gap != "" {
			prover.obligateHeritage(class, asked,
				gap+" of static "+asked.name+" does not keep the conditions of "+base.name)
		}
	}
}

func (prover *prover) obligateHeritage(node *shimast.Node, asked *field, reason string) {
	prover.obligateUnknown(asked.shape, place{
		node:      node,
		target:    target("member "+asked.name, "", "has "+asked.name, equalsText),
		path:      "",
		condition: nil,
		optional:  false,
		written:   false,
	}, reason)
}

// memberNamed is the member of a class under a name, or the class when it inherits it.
func memberNamed(analyzer *Analyzer, class *shimast.Node, name string) *shimast.Node {
	for _, member := range class.Members() {
		if declared, named := analyzer.fieldName(member); named && declared == name {
			return member.Name()
		}
	}

	return class
}

// obligateMergedMembers records that a member which only an interface of the same name declares is
// there: nothing in the class gives it.
func (prover *prover) obligateMergedMembers(class *shimast.Node) {
	analyzer := prover.analyzer

	if class.Symbol() == nil {
		return
	}

	own := analyzer.privateClassShape(class)

	for _, declaration := range analyzer.symbolOfClass(class).Declarations() {
		if declaration.Kind == shimast.KindInterfaceDeclaration {
			prover.obligatePromised(own, declaration, class)
		}
	}
}

// obligatePromised records that a class gives the members of an interface, and of what that extends.
func (prover *prover) obligatePromised(own *shape, promising, class *shimast.Node) {
	members := prover.analyzer.memberFields(promising.Members())
	for _, base := range heritageOf(promising) {
		members = append(members, prover.analyzer.shapeOf(base).fields...)
	}

	for _, promised := range members {
		_, given := own.field(promised.name)
		if !given && !promised.optional && !prover.analyzer.isContractFree(promised.shape, map[*shape]bool{}) {
			prover.obligateHeritage(class, promised,
				"the member "+promised.name+", which only the interface "+promising.Name().Text()+" declares")
		}
	}
}

// proveOverloads checks an implementation against the overloads that its callers see.
func (analyzer *Analyzer) proveOverloads(file *shimast.SourceFile, implementation *shimast.Node) {
	overloads := overloadsBefore(implementation)
	if len(overloads) == settings.EmptyLength {
		return
	}

	name := functionName(implementation)
	prover := analyzer.newProver(file, name, implementation)
	given := analyzer.signatureShape(implementation, implementation)

	for _, overload := range overloads {
		comparison := analyzer.newFunctionComparison()
		asked := analyzer.signatureShape(overload, overload)

		if gap := comparison.functionGap(given, asked); gap != "" {
			prover.obligateUnknown(asked, place{
				node:      overload,
				target:    target("overload of "+name, "", "has the overload of "+name, equalsText),
				path:      "",
				condition: nil,
				optional:  false,
				written:   false,
			}, gap+" of the implementation of "+name+" does not keep the conditions of this overload")
		}
	}

	analyzer.finish(prover)
}

// overloadsBefore are the other declarations of a function with a body.
func overloadsBefore(implementation *shimast.Node) []*shimast.Node {
	symbol := implementation.Symbol()
	if symbol == nil || implementation.Body() == nil {
		return nil
	}

	return slices.DeleteFunc(slices.Clone(symbol.Declarations()), func(declaration *shimast.Node) bool {
		return declaration.Kind != implementation.Kind || declaration.Body() != nil
	})
}
