interface Tree { readonly value: number; readonly children: readonly Tree[] }
function walk(tree: Tree): number { let sum = 0; for (const child of tree.children) { sum = walk(child); } return sum + tree.value; }
function* parts(tree: Tree): Generator<Tree, void, undefined> { yield* tree.children; }
export function run(): number { const root: Tree = { value: 1, children: [{ value: 2, children: [] }] }; let last = 0; for (const part of parts(root)) { last = part.value; } return walk(root) + last; }
