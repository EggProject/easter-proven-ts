interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree }
export function walk(tree: Tree): number { let sum = tree.value; let at: Tree = tree.children[0] ?? { value: 0, children: [] }; const kids = new Set<Tree>(); at = tree; kids.add(at); for (const kid of kids) { sum += walk(kid); } return sum; }
