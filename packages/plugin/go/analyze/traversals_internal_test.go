package analyze

import (
	"strconv"
	"strings"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// rounds are the bodies of a loop, each with the answer whether every round that is followed by
// another one calls mark.
const rounds = `
mark(); >> true
given && mark(); >> false
given ? mark() : mark(); >> true
given ? mark() : 1; >> false
[mark()][0]?.valueOf(); >> true
list?.push(mark()); >> false
const { first = mark() } = box; >> false
({ first: list = mark() } = box); >> false
({ list = mark() } = box); >> false
[list[mark()]] = [1]; >> true
({ [mark()]: list } = box); >> true
class Row { [mark()] = 1; } >> false
const run = () => mark(); >> false
switch (given) { case mark(): break; } >> true
switch (given) { case 1: break; case mark(): break; } >> false
switch (given) { case 1: mark(); break; } >> false
switch (given) { case 1: case 2: mark(); } >> false
switch (given) { case 1: default: mark(); } >> true
switch (kind) { case "a": mark(); break; case "b": mark(); } >> true
switch (kind) { case "a": mark(); break; case "b": } >> false
switch (cast) { case "a": mark(); break; case "b": mark(); } >> false
switch (maybe) { case "a": mark(); break; case undefined: mark(); } >> true
switch (maybe) { case "a": mark(); break; case null: mark(); } >> false
if (given) { stop(); } mark(); >> true
if (given) { stop(); } else { mark(); } >> true
if (given) { pretend(); } else { mark(); } >> false
if (given) { again(3); } else { mark(); } >> true
if (given) { circle(); } else { mark(); } >> false
if (given) { continue; } mark(); >> false
if (given) { break; } mark(); >> true
try { stop(); } catch { mark(); } >> true
try { mark(); } catch { } >> false
try { 1; } catch { } mark(); >> true
let own = 1; try { own = 2; break; } catch { } >> true
try { later; break; } catch { } >> false
try { given.valueOf(); break; } catch { } >> false
try { stop(); } catch ({ message = mark() }) { } >> false
try { try { stop(); } catch ({ message = 1 }) { break; } } catch { } >> false
try { try { stop(); } catch (problem) { break; } } catch { } >> true
try { return; } finally { continue; } >> false
try { given.valueOf(); } finally { mark(); } >> true
{ using lock = held; mark(); } >> true
for (const other of list) { mark(); } >> false
for (const other of (mark(), list)) { } >> true
do { mark(); } while (given); >> true
while (true) { mark(); if (given) { break; } } >> true
inner: while (true) { while (true) { break inner; } } >> false
`

// TestEveryPathOfARound verifies the search of the paths for the forms of the language.
func TestEveryPathOfARound(test *testing.T) {
	test.Parallel()

	for line := range strings.Lines(strings.TrimSpace(rounds)) {
		body, answer, _ := strings.Cut(strings.TrimSpace(line), answerSign)

		analyzer := loaded(test, `
interface Lock { [Symbol.dispose](): void }
declare let given: any; declare let list: any; declare let box: any; declare const held: Lock;
declare const mark: () => any; declare const kind: "a" | "b"; declare const maybe: "a" | undefined;
const cast = "c" as string as "a" | "b";
function stop(): never { throw new Error("stop"); }
function pretend(): never { return undefined as never; }
function again(depth: number): never { if (depth > 0) { again(depth - 1); } throw new Error("again"); }
function circle(): never { other(); pretend(); }
function other(): never { if (given) { circle(); } return pretend(); }
export function run(): void { while (true) { `+body+` } }
const later = 1;
`)
		analyzer.recursion = newRecursionProof(analyzer)
		loop := nodesOf(onlyFile(analyzer), isLoop)[settings.FirstElement]

		found := analyzer.inEveryRound(loop, func(node *shimast.Node) bool {
			return node.Kind == shimast.KindCallExpression && textOf(node) == "mark()"
		})
		if strconv.FormatBool(found) != answer {
			test.Errorf("%s\n  gives %t", body, found)
		}
	}
}
