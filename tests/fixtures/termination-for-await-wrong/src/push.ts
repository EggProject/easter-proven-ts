export async function f(items: number[]): Promise<number> { let n = 0; for await (const item of items) { items.push(item); n += item; } return n; }
