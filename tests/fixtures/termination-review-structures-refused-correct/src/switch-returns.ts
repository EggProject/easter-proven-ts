interface Link { readonly value: number; readonly next: Link | null }
function f(first: Link): number { let n = 0; let node: Link | null = first; while (node !== null) { switch (node.value) { case 3: return 7; case 1: node = node.next; break; default: node = node.next; break; } } return n; }
export function run(): number { return f({ value: 1, next: { value: 2, next: { value: 3, next: null } } }); }
