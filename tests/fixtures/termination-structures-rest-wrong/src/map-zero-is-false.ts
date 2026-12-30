interface Item { readonly name: string; edges: Item[] }
export function walk(start: Item): number { const seen = new Map<Item, number>(); const open: Item[] = [start]; let sum = 0; while (open.length > 0) { const item = open.pop(); if (item === undefined || seen.get(item)) { continue; } seen.set(item, 0); sum += 1; open.push(...item.edges); } return sum; }
export function run(): number { const a: Item = { name: "a", edges: [] }; a.edges.push(a); return walk(a); }
