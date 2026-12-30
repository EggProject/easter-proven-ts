interface Node1 { readonly value: number; leftOf28?: Node1; rightOf28?: Node1 }
export function walk(node: Node1): number { let nextOf28: Node1 | undefined = node; let sum = 0; while (nextOf28 !== undefined) { sum += nextOf28.value; nextOf28 = nextOf28.leftOf28 ?? nextOf28.rightOf28; } return sum; }
export function run(): string { const root: Node1 = { value: 1, leftOf28: { value: 2 }, rightOf28: { value: 3, leftOf28: { value: 4 } } }; root.leftOf28 = root; return String(walk(root)); }
