interface Tree { readonly value: number; readonly children: Tree[]; next?: Tree }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.children) { sum += walk(child); } return sum; }
export const shared: Tree = { value: 0, children: [] };
function grow(tree: Tree): void { tree.children.push({ value: 2, children: [] }); }
export function run(change: () => void): number { grow(shared); change(); return walk(shared); }
