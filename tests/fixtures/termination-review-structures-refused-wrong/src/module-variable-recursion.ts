interface Link { readonly value: number; readonly nextOf20: Link | null }
interface Step { readonly nextOf20: Step | null }
let node: Link | null = null;
function f(first: Link, depth: Step): number { node = first; if (depth.nextOf20 === null) { return 0; } while (node !== null) { node = node.nextOf20; f(first, depth.nextOf20); } return 1; }
export function run(): number { return f({ value: 1, nextOf20: { value: 2, nextOf20: { value: 3, nextOf20: null } } }, { nextOf20: { nextOf20: null } }); }
