export function f(batches: readonly (readonly number[])[], send: (value: number) => void): number { let n = 0; for (const batch of batches) { batch.forEach(send); n += 1; } return n; }
