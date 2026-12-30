interface Tree { readonly value: number; children: Tree[] }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.children) { sum += walk(child); } return sum; }
function deepest(list: Tree[], level: number): Tree[] { if (level <= 0 || !Number.isSafeInteger(level)) { return list; } const next = deepest(list, level - 1); return next; }
export function run(): number { const tree: Tree = { value: 1, children: [{ value: 2, children: [] }] }; const same = deepest(tree.children, 2); same.push(tree); return walk(tree); }
