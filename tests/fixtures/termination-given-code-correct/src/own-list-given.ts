export function f(fill: (list: number[]) => void): number { const own: number[] = [1]; let count = 0; for (const _one of own) { fill(own); count += 1; } return count; }
