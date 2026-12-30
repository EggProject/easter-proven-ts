interface Tree { readonly value: number; readonly children: readonly Tree[] }
function walk({ left, right }: { readonly left: Tree; readonly right: Tree }): number { let sum = left.value; for (const child of right.children) { sum += child.value + walk({ left: right, right: left }); } return sum; }
export function run(): number { const tree: Tree = { value: 1, children: [{ value: 2, children: [{ value: 3, children: [] }] }, { value: 4, children: [] }] }; return walk({ left: tree, right: tree }); }
