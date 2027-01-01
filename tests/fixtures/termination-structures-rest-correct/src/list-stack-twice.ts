interface Tree { readonly value: number; readonly children: Tree[]; readonly left?: Tree }
export function walk(root: Tree): number { let sum = 0; const open: Tree[] = [root]; while (open.length > 0) { const tree = open.pop(); if (tree === undefined) { break; } sum += tree.value; const kids: Tree[] = []; for (const child of tree.children) { kids.push(child); kids.push(child); } open.push(...kids); } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [] }], left: { value: 5, children: [] } }); }
