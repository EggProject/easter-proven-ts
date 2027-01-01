interface Tree { readonly value: number; readonly children: readonly Tree[] }
function fill(into: Tree[], from: Tree): void { for (const child of from.children) { fill(into, child); } into.push(from); }
export function walk(tree: Tree): number { const kids: Tree[] = []; fill(kids, tree); let sum = tree.value; for (const kid of kids) { sum += walk(kid); } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }] }); }
