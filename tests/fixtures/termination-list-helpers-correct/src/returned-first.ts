interface Tree { readonly value: number; readonly children: readonly Tree[] }
function first(tree: Tree): Tree | undefined { return tree.children[0]; }
export function walk(tree: Tree): number { const one = first(tree); return one === undefined ? tree.value : tree.value + walk(one); }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }] }); }
