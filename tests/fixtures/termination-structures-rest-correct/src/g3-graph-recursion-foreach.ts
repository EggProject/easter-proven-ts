interface Node1 { readonly name: string; edges: Node1[] }
function walk(node: Node1, seen: Set<Node1>): number { if (seen.has(node)) { return 0; } seen.add(node); let sum = 1; node.edges.forEach((next: Node1): void => { sum += walk(next, seen); }); return sum; }
export function run(): number { const a: Node1 = { name: "a", edges: [] }; const b: Node1 = { name: "b", edges: [a] }; a.edges.push(b, a); return walk(a, new Set<Node1>()); }
