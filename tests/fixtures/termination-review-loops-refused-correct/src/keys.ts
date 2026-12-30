export function fClearedCorrect(set: Set<number>): void { while (set.size > 0) { set.clear(); } }

export function fEmptiesAllCorrect(set: Set<number>): void { while (set.size > 0) { for (const key of set) { set.delete(key); } } }

export class QueueFieldOfClassCorrect { readonly #waiting: Set<number> = new Set([1, 2]); run(): number { let sum = 0; while (this.#waiting.size > 0) { const [key] = this.#waiting; if (key === undefined) { break; } this.#waiting.delete(key); sum = key; } return sum; } }

export function fKeyWrittenCorrect(set: Set<string>): number { let count = 0; do { for (const key of set) { count = key.length; set.delete(key); break; } } while (set.size > 0); return count; }

export function fLocalMapCorrect(most: number): void { const map = new Map([[1, 1], [2, 2]]); while (map.size > most) { const key = map.keys().next().value; if (key === undefined) { break; } map.delete(key); } }

export function fMapOfThisRoundCorrect(map: Map<number, number>): void { while (map.size > 0) { const key = map.keys().next().value; if (key === undefined) { break; } map.delete(key); } }

export function fPatternOfSetCorrect(set: Set<number>): void { while (set.size !== 0) { const [first] = set; if (first !== undefined) { set.delete(first); } else { return; } } }

export function fSizeByTruthCorrect(set: Set<number>): void { while (set.size) { const key = set.keys().next().value; if (key === undefined) { return; } set.delete(key); } }

export function fSmallestByIteratorCorrect(map: Map<number, number>, most: number): void { while (map.size > most) { const key = map.keys().next().value; if (key === undefined) { break; } map.delete(key); } }

export function fStoppedWhenFilledByAliasCorrect(set: Set<number>, second: Set<number>): void { let next = 3; while (set.size > 0) { const [key] = set; if (key === undefined) { break; } set.delete(key); second.add(next); next = (next + 1) % 9; } }
