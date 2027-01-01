interface Link { readonly value: number; readonly nextOf3: Link | null }
function f(first: Link): number { let n = 0; let node: Link | null = first; while (node !== null) { step: { if (node.value === 2) { break step; } node = node.nextOf3; } } return n; }
export function run(): number { return f({ value: 1, nextOf3: { value: 2, nextOf3: { value: 3, nextOf3: null } } }); }
