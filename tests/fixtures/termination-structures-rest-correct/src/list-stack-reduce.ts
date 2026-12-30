interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree }
export function walk(root: Tree): number { let sum = 0; const open: Tree[] = [root]; while (open.length > 0) { const tree = open.pop(); if (tree === undefined) { break; } sum += tree.value; open.push(...tree.children.reduce((all: Tree[], child: Tree): Tree[] => [...all, child, child], [])); } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [] }], left: { value: 5, children: [] } }); }
