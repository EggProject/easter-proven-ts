interface Item { readonly name: string; readonly edges: readonly Item[] }
export function walk(item: Item, seen: Set<string>): number { if (seen.has(item.name)) { return 0; } seen.add(item.name); let sum = 1; for (const next of item.edges) { sum += walk(next, new Set<string>()); } return sum; }
export function run(): number { const edges: Item[] = []; const a: Item = { name: "a", edges }; edges.push(a); return walk(a, new Set<string>()); }
