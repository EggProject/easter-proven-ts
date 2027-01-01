interface Item { readonly name: string; readonly edges: readonly Item[] }
export function walk(item: Item, seen: Set<string>): number { if (seen.has(item.name)) { return 0; } seen.add(item.name); return walk({ name: `${item.name}x`, edges: [] }, seen); }
export function run(): number { return walk({ name: "a", edges: [] }, new Set<string>()); }
