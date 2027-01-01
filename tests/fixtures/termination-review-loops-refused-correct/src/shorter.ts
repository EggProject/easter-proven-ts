export function stackEverydayCorrect(start: readonly number[]): number {
  let rest: readonly number[] = start;
  while (rest.length > 0) { rest = rest.slice(0, -1); }
  return rest.length;
}
export function batchesEverydayCorrect(start: readonly number[]): void {
  let rest: readonly number[] = start;
  while (rest.length > 0) { const batch: readonly number[] = rest.slice(0, 2); const nextEverydayCorrect: readonly number[] = rest.slice(2); rest = nextEverydayCorrect; }
}
export function trimEverydayCorrect(values: number[]): void { const most: number = 2; while (values.length > most) { values.length = most; } }
export function bothEverydayCorrect(o: { v: number[] }): void { while (o.v.length > 0) { if (o.v.length > 2) { o.v = []; } else { o.v = o.v.slice(1); } } }
export class QueueEverydayCorrect {
  #waiting: number[] = [1, 2];
  public drain(): void { while (this.#waiting.length !== 0) { const [first, ...rest] = this.#waiting; this.#waiting = rest; } }
}
