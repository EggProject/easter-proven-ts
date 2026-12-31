interface Tree { readonly value: number; readonly children: readonly Tree[] }
export function fill(into: Tree[], from: Tree): void { into.push(from); }
function walk(tree: Tree): number { let sum = tree.value; for (const kid of tree.children) { sum += walk(kid); } return sum; }
export function start(tree: Tree, into: Tree[]): number { fill(into, tree); return walk(tree); }
