interface Tree { readonly value: number; readonly children: readonly Tree[] }
interface Open { readonly value: number; readonly children: Open[] }
export function flat(tree: Open): number { return tree.children.reduce((all: Open[], child: Open): Open[] => { for (const inner of all) { all.push(inner); } all.push(child); return all; }, []).length; }
export function walk(tree: Tree): number { return flat({ value: tree.value, children: [{ value: 1, children: [] }, { value: 1, children: [] }] }); }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }] }); }
