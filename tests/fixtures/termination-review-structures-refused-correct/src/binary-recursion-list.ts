interface Node1 { readonly value: number; left?: Node1; right?: Node1 }
export function walk(node: Node1): number { let sum = node.value; for (const child of [node.left, node.right]) { if (child !== undefined) { sum += walk(child); } } return sum; }
export function run(): string { const root: Node1 = { value: 1, left: { value: 2 }, right: { value: 3, left: { value: 4 } } }; return String(walk(root)); }
