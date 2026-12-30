interface Link { readonly value: number; readonly next: Link | null }
function f(first: Link): number { let n = 0; let node: Link | null = first; outer: while (node !== null) { node = node.next; for (let i = 0; i < 2; i++) { if (i === 1) { continue outer; } n = i; } } return n; }
export function run(): number { return f({ value: 1, next: { value: 2, next: { value: 3, next: null } } }); }
