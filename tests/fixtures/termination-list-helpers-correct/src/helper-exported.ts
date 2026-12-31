interface Tree { readonly value: number; readonly children: readonly Tree[] }
export function fill(into: Tree[], from: Tree): void { for (const child of from.children) { into.push(child); } }
export function walk(tree: Tree): number { let sum = tree.value; const kids: Tree[] = []; fill(kids, tree); for (const kid of kids) { sum += walk(kid); } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }] }); }
