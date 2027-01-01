class Failure extends Error { override toString(): string { void read(); return ""; } }
export async function read(): Promise<string> { try { await Promise.reject(new Failure()); return ""; } catch (error: unknown) { return `${error}`; } }
