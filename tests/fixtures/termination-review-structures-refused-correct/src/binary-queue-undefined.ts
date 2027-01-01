interface Node1 { readonly value: number; left?: Node1; right?: Node1 }
export function walk(node: Node1): number { const open: (Node1 | undefined)[] = [node]; let sum = 0; while (open.length > 0) { const next = open.shift(); if (next === undefined) { continue; } sum += next.value; open.push(next.left, next.right); } return sum; }
export function run(): string { const root: Node1 = { value: 1, left: { value: 2 }, right: { value: 3, left: { value: 4 } } }; return String(walk(root)); }
