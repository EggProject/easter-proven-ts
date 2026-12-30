interface Tree { readonly value: number; children: Tree[] }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.children.slice()) { sum += walk(child); } return sum; }
export function run(): number { const kids: Tree[] = [{ value: 3, children: [] }]; const same = kids.fill({ value: 2, children: [] }); const root: Tree = { value: 1, children: kids }; same.push(root); return walk(root); }
