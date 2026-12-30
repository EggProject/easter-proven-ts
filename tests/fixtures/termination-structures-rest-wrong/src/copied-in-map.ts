interface Item { readonly name: string; edges: Item[] }
export function walk(start: Item): number { const seen = new Set<Item>(); const open: Item[] = [start]; let sum = 0; while (open.length > 0) { const item = open.pop(); if (item === undefined || seen.has(item)) { continue; } seen.add(item); sum += 1; open.push(...item.edges.map((next: Item): Item => ({ ...next }))); } return sum; }
export function run(): number { const a: Item = { name: "a", edges: [] }; a.edges.push(a); return walk(a); }
