interface Pair { readonly children: readonly [Pair, Pair] | readonly [] }
export function theSameAgain(pair: Pair): number { const stack: Pair[] = [pair]; let count = 0; for (let node = stack.pop(); node !== undefined; node = stack.pop()) { count += 1; stack.push(node); } return count; } // CP200
export function theRootAgain(pair: Pair): number { const stack: Pair[] = [pair]; let count = 0; for (let node = stack.pop(); node !== undefined; node = stack.pop()) { count += 1; stack.push(...pair.children); } return count; } // CP200
export function fromAnotherList(pair: Pair): number { const stack: Pair[] = [pair]; const other: Pair[] = [pair]; let count = 0; for (let node = stack.pop(); node !== undefined; node = other[0]) { count += 1; stack.push(...node.children); } return count; } // CP200

interface Named { readonly name: string }
type Written = Named & { written: Written[] };
function countWritten(one: Written): number { return one.written.map(countWritten).length; } // CP200
export function writesAPart(): number { const one: Written = { name: "a", written: [] }; one.written.push(one); return countWritten(one); }
