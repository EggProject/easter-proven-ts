export function flagCorrect(values: readonly number[]): number { let isOpen = true; let index = 0; while (isOpen) { if (index >= values.length) { isOpen = false; } else { index++; } } return index; }

export function threeCorrect(): number { let a = 3; let b = 3; let c = 3; while (a > 0) { if (c > 0) { c--; } else if (b > 0) { b--; c = 3; } else { a--; b = 3; c = 3; } } return a; }

export function unequalCorrect(values: readonly number[]): number { let index = 0; let n = 0; while (index !== values.length) { index++; n = (n + 1) % 4; } return n; }
