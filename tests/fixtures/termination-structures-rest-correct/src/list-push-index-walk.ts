interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree; readonly right?: Tree }
export function walk(tree: Tree): number { let sum = tree.value; const kids: Tree[] = []; for (const child of tree.children) { kids.push(child); } for (let index = 0; index < kids.length; index++) { const kid = kids[index]; if (kid !== undefined) { sum += walk(kid); } } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }], left: { value: 5, children: [] } }); }
