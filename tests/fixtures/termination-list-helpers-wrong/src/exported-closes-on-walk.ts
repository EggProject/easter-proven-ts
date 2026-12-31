interface Tree { readonly value: number; readonly children: readonly Tree[] }
export function fill(into: Tree[], from: Tree): void { into.push(from); }
export function walk(tree: Tree, into: Tree[], from: Tree): number { fill(into, from); let sum = tree.value; for (const kid of tree.children) { sum += walk(kid, [], kid); } return sum; }
