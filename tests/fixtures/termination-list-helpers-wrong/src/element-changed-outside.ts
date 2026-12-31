interface Tree { readonly value: number; children: Tree[] }
export function walk(tree: Tree, change: () => void): number { const kids = tree.children.reduce((all: Tree[], child: Tree): Tree[] => { all.push(child); return all; }, []); change(); let sum = 0; for (const kid of kids) { sum += deep(kid); } return sum; }
function deep(tree: Tree): number { let sum = tree.value; for (const kid of tree.children) { sum += deep(kid); } return sum; }
