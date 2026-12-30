interface Node1 { readonly label: string; items?: Node1[] }
export function walk(node: Node1): number { return (node.items ?? []).reduce((sum: number, child: Node1): number => sum + walk(child), 1); }
export function run(): string { const root: Node1 = { label: "a", items: [{ label: "b" }, { label: "c", items: [{ label: "d" }] }] }; return String(walk(root)); }
