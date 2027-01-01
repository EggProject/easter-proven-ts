export async function f(names: string[], write: (name: string) => Promise<void>): Promise<void> { for (const name of names) { await write(name); } }
