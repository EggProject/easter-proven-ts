interface Node1 { readonly label: string; itemsOf29?: Node1[] }
export function walk(node: Node1): number { const all: number[] = (node.itemsOf29 ?? []).map((child: Node1): number => walk(child)); return all.length + 1; }
export function run(): string { const root: Node1 = { label: "a", itemsOf29: [{ label: "b" }, { label: "c", itemsOf29: [{ label: "d" }] }] }; root.itemsOf29 = [root]; return String(walk(root)); }
