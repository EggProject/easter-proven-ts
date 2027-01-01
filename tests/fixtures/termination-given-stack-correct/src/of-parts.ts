interface Tree { readonly value: number; readonly children: Tree[] }
export function f(all: Tree[]): number { let n = 0; for (const one of all) { n++; all.push(...one.children); } return n; }
