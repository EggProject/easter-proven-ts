interface Link { readonly value: number; readonly nextOf1: Link | null }
function f(first: Link): number { let n = 0; let node: Link | null = first; while (node !== null) { const value = node.value; if (value > 0) { continue; } node = node.nextOf1; } return n; }
export function run(): number { return f({ value: 1, nextOf1: { value: 2, nextOf1: { value: 3, nextOf1: null } } }); }
