interface Link { readonly value: number; readonly nextOf7: Link | null }
function f(first: Link): number { let n = 0; let node: Link | null = first; while (node !== null) { try { if (node.value === 2) { return 5; } node = node.nextOf7; } finally { if (n < 9) { continue; } } } return n; }
export function run(): number { return f({ value: 1, nextOf7: { value: 2, nextOf7: { value: 3, nextOf7: null } } }); }
