interface Link { readonly value: number; readonly next: Link | null }
function f(first: Link): number { let n = 0; let node: Link | null = first; while (node !== null) { step: { if (node.value === 2) { n = 1; break step; } n = 2; } node = node.next; } return n; }
export function run(): number { return f({ value: 1, next: { value: 2, next: { value: 3, next: null } } }); }
