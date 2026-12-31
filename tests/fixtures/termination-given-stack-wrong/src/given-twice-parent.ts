interface Tree { readonly value: number; readonly children: Tree[]; readonly left?: Tree }
function count(tree: Tree): number { let n = 1; for (const child of tree.children) { n += count(child); } return n; }
export function f(all: Tree[], tree: Tree): number { let n = 0; while (all.length > 0) { const one = all.pop(); if (one === undefined) { break; } n++; all.push(...one.children); if (n === 2) { break; } } all.push(tree); return n + count(tree); }
