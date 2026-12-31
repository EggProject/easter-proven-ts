interface Tree { readonly value: number; readonly children: readonly Tree[] }
function kidsOf(tree: Tree, other: Tree): readonly Tree[] { return tree.children.length > 0 ? tree.children : [other]; }
export function walk(tree: Tree): number { let sum = tree.value; for (const kid of kidsOf(tree, tree)) { sum += walk(kid); } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }] }); }
