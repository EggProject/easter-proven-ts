interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree; readonly right?: Tree }
export function walk(tree: Tree): number { const sides = { left: tree.left, right: tree.right }; return tree.value + (sides.left === undefined ? 0 : walk(sides.left)) + (sides.right === undefined ? 0 : walk(sides.right)); }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }], left: { value: 5, children: [] } }); }
