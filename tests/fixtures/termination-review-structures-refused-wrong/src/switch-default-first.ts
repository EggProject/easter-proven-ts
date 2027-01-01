interface Link { readonly value: number; readonly nextOf5: Link | null }
function f(first: Link): number { let n = 0; let node: Link | null = first; while (node !== null) { switch (node.value) { default: node = node.nextOf5; break; case 2: n = 2; } } return n; }
export function run(): number { return f({ value: 1, nextOf5: { value: 2, nextOf5: { value: 3, nextOf5: null } } }); }
