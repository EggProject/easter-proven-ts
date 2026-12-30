package analyze

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// findSubclasses notes for each class of the project the classes that extend it.
func (flow *programFlow) findSubclasses(node *shimast.Node) {
	if node.Kind == shimast.KindIdentifier && node.Text() == "require" && !isRequireOnly(node) {
		flow.reloads = true
	}

	switch {
	case node.Kind == shimast.KindGetAccessor:
		name, isKnown := flow.memberName(node.Name())
		flow.hasElementGetter = flow.hasElementGetter || !isKnown || name == elementsName
	case isClass(node):
		flow.noteHeritage(node, node.ClassLikeData().HeritageClauses)
		flow.noteMembers(node)
	case node.Kind == shimast.KindInterfaceDeclaration:
		flow.noteHeritage(node, node.AsInterfaceDeclaration().HeritageClauses)
	default:
	}

	node.ForEachChild(func(child *shimast.Node) bool {
		flow.findSubclasses(child)

		return false
	})
}

// noteHeritage notes a class or an interface for each one that its heritage names.
func (flow *programFlow) noteHeritage(heir *shimast.Node, clauses *shimast.NodeList) {
	if clauses == nil {
		return
	}

	for _, clause := range clauses.Nodes {
		for _, heritage := range clause.AsHeritageClause().Types.Nodes {
			for _, base := range flow.basesNamed(heritage) {
				flow.subclasses[base] = append(flow.subclasses[base], heir)
			}
		}
	}
}

// basesNamed are the classes and the interfaces that a part of a heritage names.
func (flow *programFlow) basesNamed(heritage *shimast.Node) []*shimast.Node {
	var bases []*shimast.Node

	for _, declaration := range flow.declarationsOf(namedInHeritage(heritage)) {
		if base := declaredBase(declaration); base != nil {
			bases = append(bases, base)
		}
	}

	return bases
}

// namedInHeritage is what names the class or the interface in a clause: an expression after
// extends of a class, a type everywhere else.
func namedInHeritage(heritage *shimast.Node) *shimast.Node {
	if heritage.Kind == shimast.KindTypeReference {
		return heritage.AsTypeReferenceNode().TypeName
	}

	return skipOuter(heritage.Expression())
}

// noteMembers notes a class for the names of its members. Each class has a constructor.
func (flow *programFlow) noteMembers(class *shimast.Node) {
	flow.noteHolder(constructorMember, class)

	for _, member := range class.Members() {
		for _, name := range namesDeclared(member) {
			if known, isKnown := flow.memberName(name); isKnown {
				flow.noteHolder(known, class)
			}
		}
	}
}

// namesDeclared are the names that a member of a class declares: its own, or those of the
// parameters of the constructor that are fields.
func namesDeclared(member *shimast.Node) []*shimast.Node {
	var names []*shimast.Node

	if member.Kind == shimast.KindConstructor {
		for _, parameter := range member.Parameters() {
			if isParameterProperty(parameter) {
				names = append(names, parameter.Name())
			}
		}
	} else if member.Name() != nil {
		names = append(names, member.Name())
	}

	return names
}

func (flow *programFlow) noteHolder(name string, class *shimast.Node) {
	if classes := flow.holders[name]; !slices.Contains(classes, class) {
		flow.holders[name] = append(classes, class)
	}
}

// declaredBase is the class or the interface that a declaration makes, also as the value of
// a constant, or nil.
func declaredBase(declaration *shimast.Node) *shimast.Node {
	if isNamedConstant(declaration) {
		declaration = skipOuter(declaration.Initializer())
	}

	if isClass(declaration) || declaration.Kind == shimast.KindInterfaceDeclaration {
		return declaration
	}

	return nil
}

// standingKey asks which entities of the project a value of a type can be, for a member.
type standingKey struct {
	current *shimchecker.Type
	name    string
}

// eachStanding tells watch of what a value from outside among some values can be: other code
// can hand back each object of the project that has the type which the place states. A group
// stands for the classes that all types of the same shape share.
func (flow *programFlow) eachStanding(
	values *valueCell, stated []*shimchecker.Type, name string, watch func(held *entity),
) {
	flow.each(values, func(value *entity) {
		if value.kind == outsideEntity {
			for _, current := range stated {
				flow.eachOrGroup(flow.standingFor(current, name), watch)
			}
		}
	})
}

// statedTypes are the types that the source states for a value: an assertion changes nothing,
// so the type in front of it says too what the value can be.
func (flow *programFlow) statedTypes(expression *shimast.Node) []*shimchecker.Type {
	checker := flow.graph.analyzer.checker
	stated := []*shimchecker.Type{checker.GetTypeAtLocation(expression)}

	if inner := checker.GetTypeAtLocation(skipOuter(expression)); inner != stated[settings.FirstElement] {
		stated = append(stated, inner)
	}

	return stated
}

// standingFor holds the classes of the project with a member, and their objects, that a value
// of a type can be. A class stands for the types that its heritage names, whatever their type
// arguments are, and for each other type to which TypeScript lets it be assigned.
func (flow *programFlow) standingFor(current *shimchecker.Type, name string) *valueCell {
	key := standingKey{current: current, name: name}
	if known, found := flow.standing[key]; found {
		return known
	}

	standing := newCell()
	flow.standing[key] = standing

	if len(flow.holders[name]) == settings.EmptyLength || current == nil {
		return standing
	}

	for _, constituent := range flow.graph.analyzer.constituentsOf(current) {
		if constituent.Flags()&shimchecker.TypeFlagsObject != noFlags && !flow.isShapeless(constituent) {
			flow.addStanding(standing, constituent, name)
		}
	}

	return standing
}

func (flow *programFlow) addStanding(standing *valueCell, current *shimchecker.Type, name string) {
	shared := flow.standingShape(current, name)
	flow.move(flow.grouped(shared), standing)

	for _, class := range flow.namedBy(current) {
		if held := flow.class(class).instance; !shared.holds[held] && flow.holds(class, name) {
			flow.put(standing, held)
		}
	}
}

// holds reports whether a class, or one that it extends, declares a member.
func (flow *programFlow) holds(class *shimast.Node, name string) bool {
	return slices.Contains(flow.standingClasses(name).classes, class)
}

// isShapeless reports whether every object has a type.
func (flow *programFlow) isShapeless(current *shimchecker.Type) bool {
	checker := flow.graph.analyzer.checker

	return len(shimchecker.Checker_getPropertiesOfType(checker, current)) == settings.EmptyLength &&
		len(shimchecker.Checker_getSignaturesOfType(checker, current, shimchecker.SignatureKindConstruct)) ==
			settings.EmptyLength
}

// standingShape holds the classes and the objects that can be assigned to a type. Types of the
// same shape share them, so that they are compared once.
func (flow *programFlow) standingShape(current *shimchecker.Type, name string) *valueCell {
	key := shapeKey{shape: flow.shapeOf(current), name: name}
	if known, found := flow.standingShapes[key]; found {
		return known
	}

	standing := newCell()
	flow.standingShapes[key] = standing

	for _, shape := range flow.standingClasses(name).shapes {
		if flow.graph.analyzer.checker.IsTypeAssignableTo(shape.current, current) {
			for _, held := range shape.entities {
				flow.put(standing, held)
			}
		}
	}

	return standing
}

// shapeKey names the types of one shape, for a member.
type shapeKey struct {
	shape, name string
}

// standingClasses are the classes that have a member, with their shapes.
type standingClasses struct {
	classes []*shimast.Node
	shapes  []*classShape
}

// classShape are the classes, or the objects of classes, whose types have the same shape.
type classShape struct {
	current  *shimchecker.Type
	entities []*entity
}

func (flow *programFlow) standingClasses(name string) *standingClasses {
	found, isKnown := flow.classShapes[name]
	if isKnown {
		return found
	}

	found = &standingClasses{classes: flow.withDescendants(flow.holders[name]), shapes: nil}
	flow.classShapes[name] = found
	known := map[string]*classShape{}

	add := func(current *shimchecker.Type, held *entity) {
		key := flow.shapeOf(current)
		if known[key] == nil {
			known[key] = &classShape{current: current, entities: nil}
			found.shapes = append(found.shapes, known[key])
		}

		known[key].entities = append(known[key].entities, held)
	}

	for _, class := range found.classes {
		add(flow.graph.analyzer.checker.GetDeclaredTypeOfSymbol(class.Symbol()), flow.class(class).instance)
		add(flow.graph.analyzer.checker.GetTypeOfSymbol(class.Symbol()), flow.class(class).held)
	}

	return found
}

// shapeOf is a text that two types have in common only when their members are the same: the
// names, and the types or the signatures of them. A type that has more than members has a text
// of its own.
func (flow *programFlow) shapeOf(current *shimchecker.Type) string {
	checker := flow.graph.analyzer.checker
	own := typeText(current)

	if len(shimchecker.Checker_getIndexInfosOfType(checker, current)) > settings.EmptyLength ||
		flow.countSignatures(current, shimchecker.SignatureKindCall) > settings.EmptyLength ||
		flow.countSignatures(current, shimchecker.SignatureKindConstruct) > settings.EmptyLength {
		return own
	}

	var members []string

	for _, member := range shimchecker.Checker_getPropertiesOfType(checker, current) {
		if declaration := member.ValueDeclaration(); declaration == nil ||
			declaration.ModifierFlags()&shimast.ModifierFlagsNonPublicAccessibilityModifier != noFlags ||
			declaration.Name() != nil && declaration.Name().Kind == shimast.KindPrivateIdentifier {
			return own
		}

		members = append(members, fmt.Sprintf("%q %t %s", member.Name(),
			member.Flags()&shimast.SymbolFlagsOptional != noFlags, flow.memberText(checker.GetTypeOfSymbol(member))))
	}

	slices.Sort(members)

	return strings.Join(members, "\n")
}

// typeText names one type.
func typeText(current *shimchecker.Type) string {
	return strconv.FormatUint(uint64(current.Id()), settings.DecimalBase)
}

// countSignatures is how many ways a type has to be called, or to be constructed.
func (flow *programFlow) countSignatures(current *shimchecker.Type, kind shimchecker.SignatureKind) int {
	return len(shimchecker.Checker_getSignaturesOfType(flow.graph.analyzer.checker, current, kind))
}

// memberText names the type of a member: a method of one signature by the types in it.
func (flow *programFlow) memberText(current *shimchecker.Type) string {
	checker := flow.graph.analyzer.checker

	if current.Symbol() == nil || flow.countSignatures(current, shimchecker.SignatureKindCall) != singleMember ||
		flow.countSignatures(current, shimchecker.SignatureKindConstruct) > settings.EmptyLength ||
		len(shimchecker.Checker_getPropertiesOfType(checker, current)) > settings.EmptyLength {
		return typeText(current)
	}

	signature := shimchecker.Checker_getSignaturesOfType(
		checker, current, shimchecker.SignatureKindCall,
	)[settings.FirstElement]
	result := checker.GetReturnTypeOfSignature(signature)

	if !isPlainSignature(signature) || result.Flags()&shimchecker.TypeFlagsBooleanLike != noFlags {
		// The type that a predicate gives is boolean too.
		return typeText(current)
	}

	texts := []string{typeText(result)}
	for _, parameter := range signature.Parameters() {
		texts = append(texts, typeText(checker.GetTypeOfSymbol(parameter)))
	}

	return strings.Join(texts, " ")
}

// isPlainSignature reports whether a signature is told by the types of its parameters and its
// result alone.
func isPlainSignature(signature *shimchecker.Signature) bool {
	return len(signature.TypeParameters()) == settings.EmptyLength && signature.ThisParameter() == nil &&
		!signature.HasRestParameter() && signature.MinArgumentCount() == len(signature.Parameters())
}

// namedBy are the classes whose heritage leads to the class or the interface of a type.
func (flow *programFlow) namedBy(current *shimchecker.Type) []*shimast.Node {
	symbol := current.Symbol()
	if symbol == nil || current.ObjectFlags()&shimchecker.ObjectFlagsAnonymous != noFlags {
		return nil
	}

	return flow.withDescendants(symbol.Declarations())
}

// withDescendants are some classes and interfaces with all classes that extend them.
func (flow *programFlow) withDescendants(classes []*shimast.Node) []*shimast.Node {
	found, known := slices.Clone(classes), map[*shimast.Node]bool{}
	for index := settings.FirstElement; index < len(found); index++ {
		if !known[found[index]] {
			known[found[index]] = true
			found = append(found, flow.subclasses[found[index]]...)
		}
	}

	return slices.DeleteFunc(found, func(class *shimast.Node) bool {
		isKnown := known[class]
		delete(known, class)

		return !isKnown || !isClass(class)
	})
}

// declarationsOf are the declarations of the name that an expression uses.
func (flow *programFlow) declarationsOf(expression *shimast.Node) []*shimast.Node {
	switch expression.Kind {
	case shimast.KindPropertyAccessExpression:
		expression = expression.Name()
	case shimast.KindQualifiedName:
		expression = expression.AsQualifiedName().Right
	default:
	}

	if expression.Kind != shimast.KindIdentifier {
		return nil
	}

	symbol := flow.graph.analyzer.checker.GetSymbolAtLocation(expression)
	if symbol == nil {
		return nil
	}

	return flow.graph.analyzer.checker.SkipAlias(symbol).Declarations()
}

// baseClause is the clause that names the base class of a class, or nil.
func baseClause(class *shimast.Node) *shimast.Node {
	clauses := class.ClassLikeData().HeritageClauses
	if clauses == nil {
		return nil
	}

	for _, clause := range clauses.Nodes {
		heritage := clause.AsHeritageClause()
		if heritage.Token == shimast.KindExtendsKeyword && len(heritage.Types.Nodes) > settings.EmptyLength {
			return heritage.Types.Nodes[settings.FirstElement]
		}
	}

	return nil
}

// baseExpression is the expression that gives the base class of a class, or nil.
func baseExpression(class *shimast.Node) *shimast.Node {
	if clause := baseClause(class); clause != nil {
		return clause.Expression()
	}

	return nil
}

// class is the value of a class, and its instances.
func (flow *programFlow) class(node *shimast.Node) *classFlow {
	if made, found := flow.classes[node]; found {
		return made
	}

	made := &classFlow{
		held: newEntity(classEntity, node), instance: newEntity(objectEntity, node), base: newCell(),
		self: newCell(), statics: newCell(), passed: newCell(),
	}
	flow.classes[node] = made
	flow.put(made.self, made.instance)
	flow.put(made.statics, made.held)
	flow.put(flow.member(made.instance, constructorMember), made.held)
	flow.put(flow.member(made.held, prototypeMember), made.instance)
	// Each class has this member itself, and nothing can write or delete it
	// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-makeconstructor).
	made.held.declared[prototypeMember] = true

	for _, member := range node.Members() {
		flow.classMember(made, member)
	}

	if heritage := baseExpression(node); heritage != nil {
		flow.move(flow.of(heritage), made.base)
		flow.each(made.base, func(base *entity) { flow.extend(made, base) })
		flow.each(made.held.parents, func(base *entity) { flow.constructBy(made, base) })

		if constructorOf(node) == nil {
			flow.implicitConstructor(made, heritage)
		}
	}

	return made
}

// implicitConstructor passes the arguments of a class without a constructor to
// its base class.
func (flow *programFlow) implicitConstructor(made *classFlow, heritage *shimast.Node) {
	site := heritage.Parent
	flow.runners[site] = made.held.node
	call := flow.newCall(site, newCell(), flow.ignored)
	call.arguments, call.spread = []*valueCell{made.passed}, true
	call.receiver, call.constructs = made.self, true
	flow.calls = append(flow.calls, call)
	flow.each(made.held.parents, func(base *entity) { flow.enter(call, base) })
}

// extend gives a class what it inherits from a base class.
func (flow *programFlow) extend(made *classFlow, base *entity) {
	if base.kind != classEntity {
		made.instance.overrides = made.instance.overrides || base.kind == libraryEntity
		flow.put(made.instance.parents, base)
		flow.put(made.held.parents, base)

		return
	}

	inherited := flow.class(base.node)
	flow.put(made.instance.parents, inherited.instance)
	flow.put(made.held.parents, inherited.held)
}

// constructBy lets the code of a class that another one inherits from run for the objects of
// the other one.
func (flow *programFlow) constructBy(made *classFlow, base *entity) {
	if base.kind == classEntity {
		inherited := flow.class(base.node)
		flow.move(made.self, inherited.self)
		flow.move(made.statics, inherited.statics)
	}
}

// classMember adds a member of a class to its instances, or to the class itself.
func (flow *programFlow) classMember(made *classFlow, member *shimast.Node) {
	if member.ModifierFlags()&shimast.ModifierFlagsAbstract != noFlags {
		// Only a class that extends this one has the code, and it can stand in other code.
		flow.put(flow.memberCell(made.instance, member, ""), flow.outside)

		return
	}

	switch member.Kind {
	case shimast.KindConstructor:
		if isCode(member) {
			flow.constructor(made, member)
		}
	case shimast.KindMethodDeclaration, shimast.KindGetAccessor, shimast.KindSetAccessor:
		if isCode(member) {
			flow.classMethod(made, member)
		}
	case shimast.KindPropertyDeclaration:
		flow.field(made, member)
	default:
	}
}

func (flow *programFlow) classMethod(made *classFlow, member *shimast.Node) {
	owner, this := made.instance, made.self
	if isStaticMember(member) {
		owner, this = made.held, made.statics
	}

	flow.method(owner, member, this)
	flow.declare(owner, member)
}

func (flow *programFlow) field(made *classFlow, member *shimast.Node) {
	owner := made.instance
	if isStaticMember(member) {
		owner = made.held
	}

	if member.Initializer() != nil || flow.definesFields(member) {
		flow.declare(owner, member)
	}

	if member.Initializer() != nil {
		flow.move(flow.of(member.Initializer()), flow.memberCell(owner, member, ""))
	}
}

// definesFields reports whether a field without an initial value makes a member: one with the
// word declare makes none, and the option useDefineForClassFields decides about the others
// (https://www.typescriptlang.org/tsconfig/#useDefineForClassFields).
func (flow *programFlow) definesFields(field *shimast.Node) bool {
	return field.ModifierFlags()&shimast.ModifierFlagsAmbient == noFlags &&
		flow.graph.analyzer.program.TSProgram.Options().GetUseDefineForClassFields()
}

// declare notes that an entity has a member of its own, which hides the inherited
// one. An accessor hides only its own direction: the other one can be inherited.
func (flow *programFlow) declare(owner *entity, member *shimast.Node) {
	if name, known := flow.memberName(member.Name()); known && member.Kind != shimast.KindGetAccessor &&
		member.Kind != shimast.KindSetAccessor {
		owner.declared[name] = true
	}
}

// constructor connects the constructor of a class with its instances and with
// the fields that its parameters declare.
func (flow *programFlow) constructor(made *classFlow, constructor *shimast.Node) {
	function := flow.function(constructor)
	flow.move(made.self, function.this)

	for index, parameter := range constructor.Parameters() {
		if !isParameterProperty(parameter) {
			continue
		}

		field := flow.member(made.instance, parameter.Name().Text())
		flow.move(function.parameters[index], field)

		if parameter.Initializer() != nil {
			flow.move(flow.of(parameter.Initializer()), field)
		}
	}
}
