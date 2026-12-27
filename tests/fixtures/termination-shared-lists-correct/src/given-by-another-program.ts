// The program gives none of these functions one list twice. Another program can, and the
// size check in the loop stops it.
interface Holder {
  readonly list: number[];
}

export function intoField(values: readonly number[], holder: Holder): void {
  for (const value of values) {
    holder.list.push(value);
  }
}

const inObject = (from: readonly number[], to: number[]): void => {
  for (const value of from) {
    to.push(value);
  }
};

export const functions = { inObject };

function inList(from: readonly number[], to: number[]): void {
  for (const value of from) {
    to.push(value);
  }
}

export const runs: readonly ((
  from: readonly number[],
  to: number[],
) => void)[] = [inList];

export class Members {
  private readonly items: number[] = [1];

  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.items.push(value);
    }
  }

  private copy(from: readonly number[], to: number[]): void {
    for (const value of from) {
      to.push(value);
    }
  }

  public copies(): number {
    const list: number[] = [];
    this.copy([1], list);
    return list.length;
  }
}

class Counter {
  readonly #values: number[];

  public constructor(values: number[]) {
    this.#values = [...values];
  }

  public get next(): number {
    this.#values.push(1);
    return this.#values.length;
  }
}

export function countOnce(values: number[]): number {
  return new Counter(values).next;
}

export function readNext(
  values: readonly number[],
  source: { readonly next: number },
): number {
  let last = 0;
  for (const value of values) {
    last = source.next + value;
  }
  return last;
}

export default function byDefault(from: readonly number[], to: number[]): void {
  for (const value of from) {
    to.push(value);
  }
}
