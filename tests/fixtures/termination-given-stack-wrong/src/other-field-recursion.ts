interface Tree { readonly value: number; readonly children: Tree[]; readonly left?: Tree }
function count(tree: Tree): number { let n = 1; for (const child of [...tree.children]) { n += count(child); } return n; }
function f(all: Tree[]): number { let n = 0; for (const one of all) { n++; if (one.left !== undefined && n < 2) { all.push(one.left); } } return n; }
export function run(): number { const top: Tree = { value: 1, children: [] }; const left: Tree = { value: 2, children: [top] }; top.children.push({ value: 3, children: [], left }); f(top.children); return count(top); }
