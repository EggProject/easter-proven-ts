interface Node1 { readonly name: string; edges: Node1[] }
function walk(node: Node1, seen: Set<Node1>): number { const open: Node1[] = [node]; let sum = 0; while (open.length > 0) { const node = open.shift(); if (node === undefined) { break; } if (seen.has(node)) { continue; } seen.add(node); sum += 1; for (const next of node.edges) { open.push(next); } } return sum; }
export function run(): number { const a: Node1 = { name: "a", edges: [] }; const b: Node1 = { name: "b", edges: [a] }; a.edges.push(b, a); return walk(a, new Set<Node1>()); }
