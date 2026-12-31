interface Tree { readonly value: number; readonly children: readonly Tree[] }
export function f(all: (Tree | undefined)[]): number { let n = 0; for (const one of all) { n++; if (one !== undefined) { all.push(...one.children, undefined, undefined); } } return n; }
