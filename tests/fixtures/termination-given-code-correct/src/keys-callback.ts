export function f(set: Set<number>, done: (key: number) => void): void { while (set.size > 0) { const [key] = set; if (key === undefined) { break; } set.delete(key); done(key); } }
