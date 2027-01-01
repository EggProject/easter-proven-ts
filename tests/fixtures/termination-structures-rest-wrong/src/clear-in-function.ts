function reset(seen: Set<string>): void { if (seen.size > 1) { seen.clear(); } }
export function reach(graph: ReadonlyMap<string, readonly string[]>, start: string): number { const seen = new Set<string>(); const open: string[] = [start]; while (open.length > 0) { const id = open.pop(); if (id === undefined || seen.has(id)) { continue; } seen.add(id); reset(seen); open.push(...(graph.get(id) ?? [])); } return seen.size; }
export function run(): number { return reach(new Map<string, readonly string[]>([["a", ["b"]], ["b", ["a"]]]), "a"); }
