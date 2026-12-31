interface Tree { readonly value: number; readonly children: readonly Tree[] }
function fill(into: Tree[], from: Tree): void { into.push(from); }
export function walk(tree: Tree): number { let sum = tree.value; const kids: Tree[] = []; for (const child of tree.children) { fill(kids, child); } fill(kids, tree); for (const kid of kids) { sum += walk(kid); } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }] }); }
