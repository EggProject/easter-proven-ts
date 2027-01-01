interface Link { readonly value: number; readonly nextOf9: Link | null }
function f(first: Link): number { let n = 0; let node: Link | null = first; while (n < 5 || (node = node.nextOf9) !== null) { if (node === null) { n = 1; } } return n; }
export function run(): number { return f({ value: 1, nextOf9: { value: 2, nextOf9: { value: 3, nextOf9: null } } }); }
