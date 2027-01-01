interface Tree { readonly value: number; readonly children: readonly Tree[] }
export function f(all: Tree[]): number { let n = 0; while (all.length > 0) { const one = all.pop(); if (one === undefined) { break; } n++; all.push(...one.children); } return n; }
