interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree; readonly right?: Tree }
export function walk(tree: Tree): number { const sides: { left?: Tree } = { __proto__: { left: tree } } as { left?: Tree }; return tree.value + (sides.left === undefined ? 0 : walk(sides.left)); }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }], left: { value: 5, children: [] } }); }
