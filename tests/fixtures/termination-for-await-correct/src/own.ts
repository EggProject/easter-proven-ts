async function load(): Promise<number> { return 1; } export async function f(): Promise<number> { let n = 0; for await (const item of [load(), load()]) { n += item; } return n; }
