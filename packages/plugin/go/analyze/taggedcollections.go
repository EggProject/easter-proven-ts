package analyze

import (
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// taggedName is the written name of the elements when the collection holds all of a document with it, or "".
// Such a collection is live (https://dom.spec.whatwg.org/#dom-document-getelementsbytagname).
func (page *pageGrowth) taggedName() string {
	if page.held.Kind != shimast.KindCallExpression || len(page.held.Arguments()) == settings.EmptyLength {
		return ""
	}

	callee, tag := skipOuter(page.held.Expression()), skipOuter(page.held.Arguments()[settings.FirstArgument])
	if !accessedNameIs(callee, "getElementsByTagName") || !page.namesDocument(callee.Expression()) ||
		!isTextLiteral(tag) {
		return ""
	}

	return strings.ToLower(tag.Text())
}

func (page *pageGrowth) namesDocument(object *shimast.Node) bool {
	object = skipOuter(object)

	return object.Kind == shimast.KindIdentifier && object.Text() == "document" && page.analyzer.isLibraryName(object)
}

// isBodyOfTagged reports whether an expression is the body of the document whose elements with one name the
// collection holds.
func (page *pageGrowth) isBodyOfTagged(object *shimast.Node) bool {
	object = skipOuter(object)

	return page.taggedName() != "" && accessedNameIs(object, "body") && page.namesDocument(object.Expression())
}

// beginsWithTagged reports whether the text that an assignment writes behind the old one begins with an
// element of the collection.
func (page *pageGrowth) beginsWithTagged(assignment *shimast.BinaryExpression) bool {
	added := skipOuter(assignment.Right)
	if assignment.OperatorToken.Kind != shimast.KindPlusEqualsToken || !isTextLiteral(added) {
		return false
	}

	rest, isTagged := strings.CutPrefix(strings.ToLower(added.Text()), "<"+page.taggedName())

	return isTagged && strings.IndexAny(rest, " />") == settings.FirstElement
}

// makesTagged reports whether a call makes an element with the name of the collection.
func (page *pageGrowth) makesTagged(call *shimast.Node) bool {
	if !accessedNameIs(skipOuter(call.Expression()), "createElement") || len(call.Arguments()) == settings.EmptyLength {
		return false
	}

	made := skipOuter(call.Arguments()[settings.FirstArgument])

	return isTextLiteral(made) && strings.EqualFold(made.Text(), page.taggedName())
}
