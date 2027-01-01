interface Tree { readonly value: number; readonly children: Tree[]; readonly left?: Tree }
export function f(tree: Tree): number { let n = 1; const all = tree.children; const other = [tree]; while (all.length > 0) { const one = all.pop(); if (one === undefined) { break; } n++; all.push(...other); } return n; }
