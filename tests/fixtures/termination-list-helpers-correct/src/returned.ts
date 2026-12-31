interface Tree { readonly value: number; readonly children: readonly Tree[] }
function kidsOf(tree: Tree): Tree[] { const kids: Tree[] = []; for (const child of tree.children) { kids.push(child); } return kids; }
export function walk(tree: Tree): number { let sum = tree.value; for (const kid of kidsOf(tree)) { sum += walk(kid); } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }] }); }
