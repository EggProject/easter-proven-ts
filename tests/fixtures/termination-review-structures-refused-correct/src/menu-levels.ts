interface Node1 { readonly label: string; items?: Node1[] }
export function walk(node: Node1): number { let level: Node1[] = [node]; let depth = 0; while (level.length > 0) { depth += 1; level = level.flatMap((each: Node1): Node1[] => (each.items ?? [])); } return depth; }
export function run(): string { const root: Node1 = { label: "a", items: [{ label: "b" }, { label: "c", items: [{ label: "d" }] }] }; return String(walk(root)); }
