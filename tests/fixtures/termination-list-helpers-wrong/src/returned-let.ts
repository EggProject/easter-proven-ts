interface Tree { readonly value: number; readonly children: readonly Tree[] }
let kidsOf = (tree: Tree): readonly Tree[] => tree.children;
kidsOf = (tree: Tree): readonly Tree[] => [tree];
export function walk(tree: Tree): number { let sum = tree.value; for (const kid of kidsOf(tree)) { sum += walk(kid); } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }] }); }
