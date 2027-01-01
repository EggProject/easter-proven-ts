interface Link { readonly value: number; readonly nextOf6: Link | null }
function f(first: Link): number { let n = 0; let node: Link | null = first; while (node !== null) { try { if (node.value === 2) { throw new Error("two"); } node = node.nextOf6; } catch { n = 1; } } return n; }
export function run(): number { return f({ value: 1, nextOf6: { value: 2, nextOf6: { value: 3, nextOf6: null } } }); }
