export async function f(items: readonly number[]): Promise<number> { let one = 0; let n = 0; for await (one of items) { n += one; } return n; }
