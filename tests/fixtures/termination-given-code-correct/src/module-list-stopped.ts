const all: number[] = [1];
export function add(): void { all.push(1); }
export function f(visit: () => void): void { for (const _one of all) { visit(); } }
