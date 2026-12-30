interface Tree { readonly value: number; children: Tree[] }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.children) { sum += walk(child); } return sum; }
function one(list: Tree[], level: number): Tree[] { return level <= 0 || !Number.isSafeInteger(level) ? list : two(list, level - 1); }
function two(list: Tree[], level: number): Tree[] { return level <= 0 || !Number.isSafeInteger(level) ? list : one(list, level - 1); }
export function run(): number { const tree: Tree = { value: 1, children: [{ value: 2, children: [] }] }; two(tree.children, 2).push(tree); return walk(tree); }
