interface Link { readonly value: number; readonly next: Link | null }
function f(first: Link): number { let n = 0; for (let node: Link | null = first, depth = 0; node !== null; node = node.next, depth++) { n = depth; } return n; }
export function run(): number { return f({ value: 1, next: { value: 2, next: { value: 3, next: null } } }); }
