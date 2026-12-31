export async function f(): Promise<number> { const items = [1]; let n = 0; for await (const item of items) { items.push(item); n += item; } return n; }
