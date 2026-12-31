interface Tree { readonly value: number; readonly children: readonly Tree[] }
export function f(all: (Tree | undefined)[], seen: () => void): number { let n = 0; for (let index = 0; index < all.length; index++) { const one = all[index]; n++; if (one !== undefined) { all.push(...one.children); } seen(); } return n; }
