interface Tree { readonly value: number; readonly children: Tree[] }
export function f(tree: Tree): number { let n = 0; const all = tree.children; for (;;) { const one = all.pop(); if (one === undefined) { break; } n++; all.push(...one.children); } return n; }
