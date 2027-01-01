interface Item { readonly name: string; edges: Item[] }
export function walk(start: Item): number { const seen = new Set<Item>([start]); let level: Item[] = [start]; let depth = 0; while (level.length > 0) { const following: Item[] = []; for (const item of level) { for (const next of item.edges) { if (!seen.has(next)) { seen.add(next); following.push(next); } } } level = following; depth += 1; } return depth; }
export function run(): number { const a: Item = { name: "a", edges: [] }; const b: Item = { name: "b", edges: [a] }; a.edges.push(b); return walk(a); }
