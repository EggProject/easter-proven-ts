export async function f(items: Promise<number>[]): Promise<number> { let n = 0; for await (const item of items) { n += item; } return n; }
