interface Tree { readonly value: number; readonly children: Tree[] }
export function f(all: Tree[]): number { let n = 0; while (all.length > 0) { const one = all.pop(); if (one === undefined) { break; } n++; all.push(...one.children); all.push(one); } return n; }
