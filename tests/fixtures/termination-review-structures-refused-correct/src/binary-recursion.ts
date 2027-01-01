interface Node1 { readonly value: number; left?: Node1; right?: Node1 }
export function walk(node: Node1 | undefined): number { if (node === undefined) { return 0; } return node.value + walk(node.left) + walk(node.right); }
export function run(): string { const root: Node1 = { value: 1, left: { value: 2 }, right: { value: 3, left: { value: 4 } } }; return String(walk(root)); }
