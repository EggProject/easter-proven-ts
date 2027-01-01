interface Node { readonly id: number; readonly next: Node[] }
function* all(open: Node[], seen: Set<Node>): Generator<Node> { while (open.length > 0) { const node = open.pop(); if (node !== undefined && !seen.has(node)) { seen.add(node); open.push(...node.next); yield node; } } }
export function f(): number { const first: Node = { id: 1, next: [] }; first.next.push(first); const seen = new Set<Node>(); let sum = 0; for (const node of all([first], seen)) { sum += node.id; seen.clear(); } return sum; }
