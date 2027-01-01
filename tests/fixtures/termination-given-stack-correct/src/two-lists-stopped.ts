interface Tree { readonly value: number; readonly children: Tree[] }
export function f(all: Tree[], other: Tree[], extra: Tree): number { let n = 0; while (all.length > 0) { const one = all.pop(); if (one === undefined) { break; } n++; other.push(extra); all.push(...one.children); } return n; }
