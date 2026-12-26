function* three(): Generator<number, void> {
  yield 1;
  yield 2;
  yield 3;
}

function* naturals(): Generator<number, void> {
  let next = 0;
  for (;;) {
    yield next;
    next = next + 1;
  }
}

function* passesOn(): Generator<number, void> {
  yield* three();
}

function* doubled(): Generator<number, void> {
  for (const value of naturals()) {
    yield value * 2;
  }
}

function* elements(all: ReadonlySet<number>): Generator<number, void> {
  for (const item of all) {
    yield item;
  }
}

function* largeElements(all: readonly number[]): Generator<number, void> {
  for (const item of all) {
    if (item > 3) {
      yield item;
    }
  }
}

class Prices {
  public *[Symbol.iterator](): Generator<number, void> {
    yield 1;
    yield 2;
  }
}

class Ordered {
  private readonly items: number[] = [1, 2];

  public [Symbol.iterator](): Iterator<number> {
    return this.items.values();
  }
}

export const spreadOfFinite = (): number[] => [...three()];
export const spreadOfDelegation = (): number[] => [...passesOn()];
export const mappedFinite = (): number[] => Array.from(three(), (value: number): number => value + 1);
export const spreadOfParameter = (all: ReadonlySet<number>): number[] => [...elements(all)];
export const spreadOfFiltered = (all: readonly number[]): number[] => [...largeElements(all)];
export const spreadOfObject = (): number[] => [...new Prices()];
export const spreadOfOrdered = (): number[] => [...new Ordered()];
export const setOfArray = (): Set<number> => new Set([1, 2]);
export const countOfKeys = (all: ReadonlyMap<string, number>): number => [...all.keys()].length;
export const countOfFields = (all: ReadonlyMap<string, number>): number => Object.keys(Object.fromEntries(all)).length;
export const filteredSet = (all: ReadonlySet<number>): number[] =>
  all
    .values()
    .filter((value: number): boolean => value > 3)
    .toArray();
export const sizeOfUnion = (left: Set<number>, right: ReadonlySet<number>): number => left.union(right).size;

// The generator has no end, and its reader stops.
export function firstNatural(): number {
  for (const value of naturals()) {
    return value;
  }
  return 0;
}

export function firstDoubled(): number {
  for (const value of doubled()) {
    return value;
  }
  return 0;
}

export function firstTwo(): number {
  const [first, second]: Iterable<number> = naturals();
  return (first ?? 0) + (second ?? 0);
}

export const firstThree = (): number[] =>
  naturals()
    .map((value: number): number => value * 2)
    .take(3)
    .toArray();

// Nothing else holds the set, so no code can add to it during the await.
export async function ownSet(): Promise<number> {
  const own: Set<number> = new Set([1]);
  let last = 0;
  for (const item of elements(own)) {
    await Promise.resolve();
    last = item;
  }
  return last;
}

export async function copiedSet(all: ReadonlySet<number>): Promise<number> {
  let count = 0;
  for (const _item of [...all]) {
    await Promise.resolve();
    count = count + 1;
  }
  return count;
}

export function flattened(): number[] {
  return [1]
    .values()
    .flatMap((value: number): number[] => [value, value + 1])
    .toArray();
}
