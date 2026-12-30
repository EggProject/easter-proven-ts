interface Node { readonly id: number; readonly next: Node[] }
function ring(): Node { const first: Node = { id: 1, next: [] }; first.next.push(first); return first; }
function tag(parts: TemplateStringsArray, all: Set<Node>): number { all.clear(); return parts.length; }
export function f(): number { const seen = new Set<Node>(); const open = [ring()]; let sum = 0; while (open.length > 0) { const node = open.pop(); if (node !== undefined && !seen.has(node)) { seen.add(node); open.push(...node.next); sum += node.id; sum += tag`a${seen}b`; } } return sum; }
