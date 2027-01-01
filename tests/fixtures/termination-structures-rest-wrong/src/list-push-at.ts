interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree }
export function walk(tree: Tree): number { let sum = tree.value; const kids: Tree[] = [...tree.children]; kids.push(tree); const last = kids.at(-1); if (last !== undefined) { sum += walk(last); } const first = kids[0]; if (first !== undefined) { sum += walk(first); } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }], left: { value: 5, children: [] } }); }
