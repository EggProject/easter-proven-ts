// Each getter runs code that adds an element to the Set that is read, and no function
// that another program calls with this Set and this object ends.

export const all = new Set<number>([1]);

function addOne(): number {
  all.add(all.size + 1);
  return 1;
}

export class Harmless {
  public get weight(): number {
    return 1;
  }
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

// What the function does stands in no place that the plugin finds by a name.
export class CallsAField {
  readonly #run: () => number;

  public constructor(run: () => number) {
    this.#run = run;
  }

  public get width(): number {
    return this.#run();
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

export class AddsToWhatItGets {
  public set target(value: Set<number>) {
    value.add(value.size + 1);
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

export function callField(from: ReadonlySet<number>, box: { readonly width: number }): number {
  let last = 0;
  for (const item of from) {
    last = box.width + item;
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

export function handOver(from: Set<number>, holder: AddsToWhatItGets): void {
  for (const _item of from) {
    holder.target = from;
  }
}
