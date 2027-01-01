interface Tree { readonly value: number; readonly children: Tree[]; next?: Tree }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.children) { sum += walk(child); } return sum; }
class Keeper { readonly all: Tree[] = []; add(tree: Tree): void { this.all.push(tree); } }
export const keeper = new Keeper();
export function run(change: () => void): number { const tree: Tree = { value: 1, children: [] }; keeper.add(tree); change(); return walk(tree); }
