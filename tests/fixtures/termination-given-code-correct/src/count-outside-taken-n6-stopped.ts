interface Tree { readonly value: number; readonly children: readonly Tree[] }
export function f(all: (number)[], seen: () => void): number { let n = 0; while (all.length > 0) { all.pop(); n++; seen(); } return n; }
