interface Link { readonly value: number; readonly nextOf2: Link | null }
function f(first: Link): number { let n = 0; let node: Link | null = first; outer: while (node !== null) { for (let i = 0; i < 2; i++) { if (i === 1) { continue outer; } } node = node.nextOf2; } return n; }
export function run(): number { return f({ value: 1, nextOf2: { value: 2, nextOf2: { value: 3, nextOf2: null } } }); }
