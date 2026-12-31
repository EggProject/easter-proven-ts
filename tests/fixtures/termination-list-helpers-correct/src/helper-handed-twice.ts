interface Tree { readonly value: number; readonly children: readonly Tree[] }
function put(into: Tree[], tree: Tree): void { into.push(tree); }
function fill(into: Tree[], from: Tree): void { for (const child of from.children) { put(into, child); } }
export function walk(tree: Tree): number { let sum = tree.value; const kids: Tree[] = []; fill(kids, tree); for (const kid of kids) { sum += walk(kid); } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }] }); }
