interface Tree { readonly value: number; readonly kids: Tree[]; readonly up?: Tree }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.kids.slice()) { sum += walk(child); } return sum; }
export function run(): number { const tree: Tree = { value: 1, kids: [] }; tree.kids.push({ value: 2, kids: [], up: tree }); return walk(tree); }
