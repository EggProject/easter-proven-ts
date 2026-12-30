export function fAddedAgainWrong(map: Map<number, number>): void { while (map.size > 0) { const key = map.keys().next().value; if (key === undefined) { break; } map.delete(key); map.set(key, 1); } }

export function fBeforeTheLoopWrong(set: Set<number>): void { const key = set.values().next().value; while (set.size > 0) { if (key === undefined) { break; } set.delete(key); } }

export function fCaughtWrong(set: Set<number>): void { while (set.size > 0) { try { const [key] = set; if (key !== undefined) { if (key > 0) { throw new Error("x"); } set.delete(key); } } catch { } } }

export function fClearedMayBeEmptyWrong(set: Set<number>, most: number): void { while (set.size > most) { set.clear(); } }

export function fContinueOuterWrong(set: Set<number>): void { outer: while (set.size > 0) { for (const key of set) { if (key > 0) { continue outer; } set.delete(key); } } }

export function fEmptyingBreaksFirstWrong(set: Set<number>): void { while (set.size > 0) { for (const key of set) { if (key < 9) { break; } set.delete(key); } } }

export function fEmptyingMayBeEmptyWrong(set: Set<number>, most: number): void { while (set.size > most) { for (const key of set) { set.delete(key); break; } } }

export function fFilledByACallbackWrong(set: Set<number>, done: (key: number) => void): void { while (set.size > 0) { const [key] = set; if (key === undefined) { break; } set.delete(key); done(key); } }

export class QueueFilledByAMethodWrong { readonly #waiting: Set<number> = new Set([1, 2]); #again(key: number): void { this.#waiting.add(key); } run(): void { while (this.#waiting.size > 0) { const [key] = this.#waiting; if (key === undefined) { break; } this.#waiting.delete(key); this.#again(key); } } }

function fFilledByTheSameListWrong(set: number[], second: number[]): void { while (set.length > 0) { set.pop(); second.push(1); } }
export function gFilledByTheSameListWrong(): void { const both = [1, 2]; fFilledByTheSameListWrong(both, both); }

function fFilledByTheSameSetWrong(set: Set<number>, second: Set<number>): void { let next = 3; while (set.size > 0) { const [key] = set; if (key === undefined) { break; } set.delete(key); second.add(next); next = (next + 1) % 9; } }
export function gFilledByTheSameSetWrong(): void { const both = new Set([1, 2]); fFilledByTheSameSetWrong(both, both); }

export function fNestedQueueWrong(set: Set<number>): void { let next = 3; while (set.size > 0) { for (const key of set) { set.delete(key); next = (next + 1) % 50; set.add(next); break; } } }

export function fNotAskedWrong(set: Set<number | undefined>, most: number): void { while (set.size > most) { const key = set.values().next().value; set.delete(key); } }

export function fOneBranchWrong(set: Set<number>): void { while (set.size > 0) { const [key] = set; if (key === undefined) { break; } if (key > 1) { set.delete(key); } } }

export function fOtherKeyWrong(map: Map<number, number>, other: number): void { while (map.size > 0) { const key = map.keys().next().value; if (key === undefined) { break; } map.delete(other); } }

export function fOtherMapWrong(map: Map<number, number>, second: Map<number, number>): void { while (map.size > 0) { const key = second.keys().next().value; if (key === undefined) { break; } map.delete(key); } }

export function fReplacedVariableWrong(): void { let set = new Set([1]); while (set.size > 0) { const [key] = set; if (key === undefined) { break; } set.delete(key); set = new Set([1]); } }

export function fSecondOfPatternWrong(set: Set<number>): void { while (set.size > 0) { const [, key = 0] = set; set.delete(key); } }

export function fThrownInForWrong(set: Set<number>): void { while (set.size > 0) { try { for (const key of set) { if (key > 0) { throw new Error("x"); } set.delete(key); } } catch { } } }

function checkTryInFrontWrong(key: number): void { if (key > 0) { throw new Error("x"); } }
export function fTryInFrontWrong(set: Set<number>): void { while (set.size > 0) { const [key] = set; if (key === undefined) { break; } try { checkTryInFrontWrong(key); set.delete(key); } catch { } } }

export function fUnionOfSetAndMapWrong(set: Set<number> | Map<number, number>): void { while (set.size > 0) { const key = set.values().next().value; if (key === undefined) { break; } set.delete(key); } }

export function fValueForKeyWrong(map: Map<number, number>): void { while (map.size > 0) { const key = map.values().next().value; if (key === undefined) { break; } map.delete(key); } }

export async function fWithAnAwaitWrong(set: Set<number>, wait: () => Promise<void>): Promise<void> { while (set.size > 0) { const [key] = set; if (key === undefined) { break; } set.delete(key); await wait(); } }
