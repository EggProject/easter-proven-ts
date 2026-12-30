export function f(fill: (list: number[]) => void): number { const own: number[] = [1]; let sum = 0; for (const _one of own) { fill(own); sum += 1; } return sum; }
