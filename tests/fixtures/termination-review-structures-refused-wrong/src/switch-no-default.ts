interface Link { readonly value: number; readonly nextOf4: Link | null }
function f(first: Link): number { let n = 0; let node: Link | null = first; while (node !== null) { switch (node.value) { case 1: node = node.nextOf4; break; case 3: node = node.nextOf4; } } return n; }
export function run(): number { return f({ value: 1, nextOf4: { value: 2, nextOf4: { value: 3, nextOf4: null } } }); }
