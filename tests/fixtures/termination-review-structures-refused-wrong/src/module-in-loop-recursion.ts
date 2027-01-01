interface Link { readonly value: number; readonly nextOf21: Link | null }
interface Step { readonly nextOf21: Step | null }
let node: Link | null = null;
function f(first: Link, depth: Step): number { let one = 0; for (node = first; node !== null; node = node.nextOf21) { if (depth.nextOf21 === null) { return 1; } one += f(first, depth.nextOf21); } return one; }
export function run(): number { return f({ value: 1, nextOf21: { value: 2, nextOf21: { value: 3, nextOf21: null } } }, { nextOf21: { nextOf21: null } }); }
