export function runEmptiedInBranchWrong(start: number[]): void { let queue: number[] = start; while (queue.length > 0) { if (queue.length > 3) { queue = []; } } }

export function runEmptiedThenFilledWrong(start: number[]): void { let queue: number[] = start; while (queue.length > 0) { queue = []; queue.push(1); } }

export function runFieldAliasWrong(one: { v: number[] }, other: { v: number[] }): void { while (one.v.length > 0) { one.v = one.v.slice(1); other.v = [1]; } }

export class RunnerFieldCalledWrong {
  #waiting: number[] = [1];
  #fill(): void { this.#waiting = [1]; }
  public run(): void { while (this.#waiting.length > 0) { this.#waiting = this.#waiting.slice(1); this.#fill(); } }
}

export function runFieldOtherObjectWrong(one: { v: number[] }, other: { v: number[] }): void { while (one.v.length > 0) { one.v = one.v.slice(1); other.v = [1]; one = other; } }

export function runFieldRestPushedWrong(o: { v: number[] }): void { while (o.v.length > 0) { const rest: number[] = o.v.slice(1); o.v = rest; rest.push(1); } }

export function runLengthAboveLimitWrong(values: number[]): void { while (values.length > 2) { values.length = 3; } }

export function runLengthToLimitWrong(values: number[]): void { while (values.length >= 2) { values.length = 2; } }

export function runLimitMovesTwinWrong(values: number[]): void { let limit: number = 2; while (values.length > limit) { limit = 5 - limit; values.length = limit; if (limit === 3) { limit = 2; } } }

export function runLimitMovesWrong(values: number[], most: number): void { let limit: number = most; while (values.length > limit) { limit += 1; values.length = limit; values.length = values.length + 1; } }

export function runRestAliasGrowsWrong(start: readonly number[]): void {
  let queue: readonly number[] = start;
  while (queue.length > 0) { const rest: number[] = queue.slice(1); const otherRestAliasGrowsWrong: number[] = rest; otherRestAliasGrowsWrong.push(1); queue = rest; }
}

function fillRestGivenAwayWrong(list: number[]): void { list.push(1); }
export function runRestGivenAwayWrong(start: readonly number[]): void {
  let queue: readonly number[] = start;
  while (queue.length > 0) { const rest: number[] = queue.slice(1); fillRestGivenAwayWrong(rest); queue = rest; }
}

export function runRestOfAnotherWrong(start: readonly number[], other: readonly number[]): void {
  let queue: readonly number[] = start;
  while (queue.length > 0) { const rest: readonly number[] = other.slice(1); queue = rest; }
}

export function runSliceFromEndStartWrong(start: readonly number[]): void {
  let queue: readonly number[] = start;
  while (queue.length > 0) { queue = queue.slice(-1); }
}

export function runSliceZeroEndWrong(start: readonly number[]): void {
  let queue: readonly number[] = start;
  while (queue.length > 0) { queue = queue.slice(0, 1); }
}

export function runSpliceBehindWrong(queue: number[]): void { while (queue.length > 0) { queue.splice(queue.length, 1); } }

export function runSpliceOtherLengthWrong(queue: number[], other: number[]): void { while (queue.length > 0) { queue.splice(0, other.length); } }

export function runSplicePlusWrong(queue: number[]): void { while (queue.length > 0) { queue.splice(queue.length - 0, 1); } }

export function runSplicePutsInWrong(queue: number[]): void { while (queue.length > 0) { queue.splice(-1, 1, 5); } }

export function runSpliceZeroCountWrong(queue: number[]): void { while (queue.length > 0) { queue.splice(-1, 0); } }
