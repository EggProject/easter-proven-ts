interface Tree { readonly value: number; readonly children: Tree[]; readonly left?: Tree }
function f(tree: Tree): number { let n = 0; const all = tree.children; for (;;) { const one = all.pop(); if (one === undefined) { break; } n++; all.push(...one.children); } return n; }
export function run(): number { return f({ value: 1, children: [{ value: 2, children: [{ value: 3, children: [] }] }] }); }
