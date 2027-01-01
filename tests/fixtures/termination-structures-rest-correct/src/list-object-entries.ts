interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree; readonly right?: Tree }
export function walk(tree: Tree): number { let sum = tree.value; for (const [name, kid] of Object.entries({ left: tree.left, right: tree.right })) { if (kid !== undefined) { sum += walk(kid) + name.length; } } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }], left: { value: 5, children: [] } }); }
