interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree; readonly right?: Tree }
export function walk(tree: Tree): number { let sum = tree.value; let kids: readonly Tree[] = []; if (tree.value > 1) { kids = tree.children; } for (const kid of kids) { sum += walk(kid); } return sum; }
export function run(): number { return walk({ value: 2, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }], left: { value: 5, children: [] } }); }
