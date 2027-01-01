interface Tree { readonly value: number; readonly children: Tree[]; readonly left?: Tree }
function count(tree: Tree): number { let n = 1; for (const child of tree.children) { n += count(child); } return n; }
function flat(all: Tree[]): number { let n = 0; for (const one of all) { n++; all.push(...one.children); } return n; }
export function f(tree: Tree): number { return flat(tree.children) + count(tree); }
