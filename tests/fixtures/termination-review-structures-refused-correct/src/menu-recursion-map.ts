interface Node1 { readonly label: string; items?: Node1[] }
export function walk(node: Node1): number { const all: number[] = (node.items ?? []).map((child: Node1): number => walk(child)); return all.length + 1; }
export function run(): string { const root: Node1 = { label: "a", items: [{ label: "b" }, { label: "c", items: [{ label: "d" }] }] }; return String(walk(root)); }
