interface Node { readonly id: number; readonly next: Node[] }
function ring(): Node { const first: Node = { id: 1, next: [] }; first.next.push(first); return first; }

export function f(): number { const seen = new Set<Node>(); const open = [ring()]; let sum = 0; while (open.length > 0) { const node = open.pop(); if (node !== undefined && !seen.has(node)) { seen.add(node); open.push(...node.next); sum += node.id; const held = { toJSON(): number { seen.clear(); return 1; } }; JSON.stringify(held); } } return sum; }
