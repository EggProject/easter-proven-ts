export async function f(): Promise<void> { await Promise.resolve(); void f(); }
