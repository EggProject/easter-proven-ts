interface Item { name: string; next: Item | undefined }
export function walk(start: Item): number { const seen = new Set<Item>(); const open: Item[] = [start]; let sum = 0; while (open.length > 0) { const item = open.pop(); if (item === undefined || seen.has(item)) { continue; } seen.add(item); sum += 1; item.next = { name: "b", next: undefined }; if (item.next !== undefined) { open.push(item.next); } } return sum; }
export function run(): number { return walk({ name: "a", next: undefined }); }
