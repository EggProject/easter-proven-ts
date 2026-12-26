package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// findSubclasses notes for each class of the project the classes that extend it.
func (flow *valueFlow) findSubclasses(node *shimast.Node) {
	if node.Kind == shimast.KindIdentifier && node.Text() == "require" && !isRequireOnly(node) {
		flow.reloads = true
	}

	if isClass(node) {
		flow.noteSubclass(node)
	}

	node.ForEachChild(func(child *shimast.Node) bool {
		flow.findSubclasses(child)

		return false
	})
}

// noteSubclass notes a class for the class that it extends.
func (flow *valueFlow) noteSubclass(class *shimast.Node) {
	heritage := baseExpression(class)
	if heritage == nil {
		return
	}

	for _, declaration := range flow.declarationsOf(skipOuter(heritage)) {
		if isClass(declaration) {
			flow.subclasses[declaration] = append(flow.subclasses[declaration], class)
		}
	}
}

// declarationsOf are the declarations of the name that an expression uses.
func (flow *valueFlow) declarationsOf(expression *shimast.Node) []*shimast.Node {
	if expression.Kind == shimast.KindPropertyAccessExpression {
		expression = expression.Name()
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

// constructorOf is the constructor with a body of a class, or nil.
func constructorOf(class *shimast.Node) *shimast.Node {
	members := class.Members()

	index := slices.IndexFunc(members, func(member *shimast.Node) bool {
		return member.Kind == shimast.KindConstructor && member.Body() != nil
	})
	if index < settings.EmptyLength {
		return nil
	}

	return members[index]
}

// class is the value of a class, and its instances.
func (flow *valueFlow) class(node *shimast.Node) *classFlow {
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

	for _, member := range node.Members() {
		flow.classMember(made, member)
	}

	if heritage := baseExpression(node); heritage != nil {
		flow.move(flow.of(heritage), made.base)
		flow.each(made.base, func(base *entity) { flow.extend(made, base) })

		if constructorOf(node) == nil {
			flow.implicitConstructor(made, heritage)
		}
	}

	return made
}

// implicitConstructor passes the arguments of a class without a constructor to
// its base class.
func (flow *valueFlow) implicitConstructor(made *classFlow, heritage *shimast.Node) {
	site := heritage.Parent
	flow.runners[site] = made.held.node
	call := flow.newCall(site, newCell())
	call.arguments, call.spread = []*valueCell{made.passed}, true
	call.receiver, call.constructs = made.self, true
	flow.calls = append(flow.calls, call)
	flow.each(made.base, func(base *entity) { flow.enter(call, base) })
}

// extend gives a class what it inherits from a base class.
func (flow *valueFlow) extend(made *classFlow, base *entity) {
	if base.kind != classEntity {
		made.instance.overrides = made.instance.overrides || base.kind == libraryEntity
		flow.put(made.instance.parents, base)
		flow.put(made.held.parents, base)

		return
	}

	inherited := flow.class(base.node)
	flow.put(made.instance.parents, inherited.instance)
	flow.put(made.held.parents, inherited.held)
	flow.move(made.self, inherited.self)
	flow.move(made.statics, inherited.statics)
}

// classMember adds a member of a class to its instances, or to the class itself.
func (flow *valueFlow) classMember(made *classFlow, member *shimast.Node) {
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

func (flow *valueFlow) classMethod(made *classFlow, member *shimast.Node) {
	owner, this := made.instance, made.self
	if isStaticMember(member) {
		owner, this = made.held, made.statics
	}

	flow.method(owner, member, this)
	flow.declare(owner, member)
}

func (flow *valueFlow) field(made *classFlow, member *shimast.Node) {
	owner := made.instance
	if isStaticMember(member) {
		owner = made.held
	}

	flow.declare(owner, member)

	if member.Initializer() != nil {
		flow.move(flow.of(member.Initializer()), flow.memberCell(owner, member, ""))
	}
}

// declare notes that an entity has a member of its own, which hides the inherited
// one. An accessor hides only its own direction: the other one can be inherited.
func (flow *valueFlow) declare(owner *entity, member *shimast.Node) {
	if name, known := flow.memberName(member.Name()); known && member.Kind != shimast.KindGetAccessor &&
		member.Kind != shimast.KindSetAccessor {
		owner.declared[name] = true
	}
}

// constructor connects the constructor of a class with its instances and with
// the fields that its parameters declare.
func (flow *valueFlow) constructor(made *classFlow, constructor *shimast.Node) {
	function := flow.function(constructor)
	flow.move(made.self, function.this)

	for index, parameter := range constructor.Parameters() {
		if parameter.ModifierFlags()&shimast.ModifierFlagsParameterPropertyModifier == noFlags {
			continue
		}

		field := flow.member(made.instance, parameter.Name().Text())
		flow.move(function.parameters[index], field)

		if parameter.Initializer() != nil {
			flow.move(flow.of(parameter.Initializer()), field)
		}
	}
}
