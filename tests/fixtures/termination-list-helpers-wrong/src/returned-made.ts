interface Tree { readonly value: number; readonly children: readonly Tree[] }
function next(tree: Tree): Tree { return { value: tree.value, children: tree.children }; }
export function walk(tree: Tree): number { return tree.value + walk(next(tree)); }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }] }); }
