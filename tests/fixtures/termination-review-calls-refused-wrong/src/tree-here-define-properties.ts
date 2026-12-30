interface Tree { children: Tree[]; name?: string }
function walk(tree: Tree): number { let count = 1; for (const child of tree.children) { count += walk(child); } return count; }
export function run(): number { const root: Tree = { children: [] }; Object.defineProperties(root, { children: { value: [root] } }); return walk(root); }
