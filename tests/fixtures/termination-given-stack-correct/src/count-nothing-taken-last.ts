interface Tree { readonly value: number; readonly children: readonly Tree[] }
export function f(all: (Tree | null)[]): number { let n = 0; for (;;) { const one = all.pop(); if (one === undefined) { break; } n++; if (one !== null) { all.push(...one.children); } } return n; }
