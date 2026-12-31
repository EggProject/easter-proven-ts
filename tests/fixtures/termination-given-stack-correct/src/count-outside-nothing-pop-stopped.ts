interface Tree { readonly value: number; readonly children: readonly Tree[] }
export function f(all: (Tree | undefined)[], seen: () => void): number { let n = 0; while (all.length > 0) { const one = all.pop(); n++; if (one !== undefined) { all.push(...one.children); } seen(); } return n; }
