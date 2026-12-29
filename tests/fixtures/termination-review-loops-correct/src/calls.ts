export class Total {
  #last = 0;

  #count(value: number): void;
  #count(value: number): void {
    this.#last = value;
  }

  public all(values: readonly number[]): number {
    for (const value of values) {
      this.#count(value);
    }
    return Number.isInteger(this.#last) ? 1 : 0;
  }
}

export class Counter {
  public last = 0;

  public add(value: number): void;
  public add(value: number): void {
    this.last = value;
  }
}

export function addAll(values: readonly number[], counter: Counter): void {
  for (const value of values) {
    counter.add(value);
  }
}

// The class that new makes an object of has no name.
export function withoutName(names: readonly string[]): number {
  const cache = new (class {
    readonly #items: string[] = [];

    public get(): string[] {
      return this.#items;
    }
  })();
  for (const name of names) {
    cache.get().push(name);
  }
  return cache.get().length;
}

export function grouped(names: readonly string[]): number {
  const groups: Map<string, string[]> = new Map<string, string[]>();
  for (const name of names) {
    const list: string[] = groups.get(name) ?? [];
    list.push(name);
    groups.set(name, list);
  }
  return groups.size;
}
