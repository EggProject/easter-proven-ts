interface Link { readonly value: number; readonly nextOf8: Link | null }
function f(first: Link): number { let n = 0; let node: Link | null; for (node = first; node !== null; node = node.nextOf8) { n = node.value; if (n === 3) { node = first; } } return n; }
export function run(): number { return f({ value: 1, nextOf8: { value: 2, nextOf8: { value: 3, nextOf8: null } } }); }
