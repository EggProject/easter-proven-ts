interface Tree { readonly value: number; readonly children: readonly Tree[] }
export function f(all: (number)[], seen: () => void): number { let n = 0; while (all.length > 0) { const one = all.pop(); if (one === null) { return 1; } n++; seen(); } return n; }
