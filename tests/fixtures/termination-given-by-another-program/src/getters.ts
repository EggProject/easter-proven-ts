// Each getter runs code that adds an element to the Set that is read. Only another program
// gives a function this Set and this object together, and the emitted count stops the loop.

export const all = new Set<number>([1]);

function addOne(): number {
  all.add(all.size + 1);
  return 1;
}

export class CallsAFunction {
  public get weight(): number {
    return addOne();
  }
}

export class ReadsAnotherGetter {
  public get height(): number {
    return this.depth;
  }

  public get depth(): number {
    return addOne();
  }
}

export class AddsToItsOwnSet {
  readonly #kept: Set<number>;

  public constructor(kept: Set<number>) {
    this.#kept = kept;
  }

  public get length(): number {
    this.#kept.add(this.#kept.size + 1);
    return 1;
  }
}

export function weigh(from: ReadonlySet<number>, box: { readonly weight: number }): number {
  let last = 0;
  for (const item of from) {
    last = box.weight + item;
  }
  return last;
}

export function measure(from: ReadonlySet<number>, box: { readonly height: number }): number {
  let last = 0;
  for (const item of from) {
    last = box.height + item;
  }
  return last;
}

export function ownSet(from: ReadonlySet<number>, rope: { readonly length: number }): number {
  let last = 0;
  for (const item of from) {
    last = rope.length + item;
  }
  return last;
}
