interface Item { readonly name: string; readonly edges: readonly Item[] }
export function walk(start: Item): number { const open: Item[] = [start]; const seen = new WeakSet<Item>(); let sum = 0; while (open.length > 0) { const item = open.pop(); if (item === undefined || seen.has(item)) { continue; } seen.add(item); sum += 1; open.push(...item.edges); } return sum; }
export function run(): number { const edges: Item[] = []; const a: Item = { name: "a", edges }; edges.push(a); return walk(a); }
