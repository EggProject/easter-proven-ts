const storedC1Correct: number[] = [];
export function storeAllC1Correct(from: readonly number[]): void { for (const value of from) { storedC1Correct.push(value); } }

const storedC2Correct: number[] = [];
const putC2Correct = (value: number): number => storedC2Correct.push(value);
export function storeAllC2Correct(from: readonly number[]): void { for (const value of from) { putC2Correct(value); } }

export function bothC3Correct(list: readonly number[]): boolean { const known = new Set<number>([1]); const hasC3Correct = (value: number): boolean => known.has(value); let lastC3Correct = false; for (const value of list) { lastC3Correct = hasC3Correct(value); } return lastC3Correct; }

export function lowestC4Correct(list: readonly number[]): number { let last = 0; for (const value of list) { last = Math.min(value, 1); } return last; }

export function fFloorIndexCorrect(list: readonly number[]): number { const floor = Math.floor; let sumFloorIndexCorrect = 0; for (let i = 0; i < list.length; i++) { sumFloorIndexCorrect = floor(i); } return sumFloorIndexCorrect; }
