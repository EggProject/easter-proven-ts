export function flagStaysWrong(values: readonly number[]): number { let isOpen = true; let index = 0; while (isOpen) { if (index >= values.length) { isOpen = true; } else { index++; } } return index; }

export function flagSwingsWrong(count: number): number { let isOpen = true; let rounds = 0; while (rounds < 5) { isOpen = !isOpen; if (count === 0) { rounds++; } } return isOpen ? 1 : 0; }

export function threeAgainWrong(): number { let a = 3; let b = 3; let c = 3; while (a > 0) { if (c > 0) { c--; } else if (b > 0) { b--; c = 3; } else { b = 3; c = 3; } } return a; }

export function unequalByTwoWrong(values: readonly number[]): number { let index = 0; let n = 0; while (index !== values.length) { index += 2; n = (n + 1) % 4; } return n; }

export function unequalGivenWrong(last: number): number { let index = 0; let n = 0; while (index !== last) { index++; n = (n + 1) % 4; } return n; }
