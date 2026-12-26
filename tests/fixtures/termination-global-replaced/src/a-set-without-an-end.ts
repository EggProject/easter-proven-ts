class Endless {
  public add(): void {}
  public *[Symbol.iterator](): Generator<number, void, unknown> {
    for (let index = 0; index < 1; index += 0) {
      yield index;
    }
  }
}

export function replace(name: string): void {
  (globalThis as unknown as Record<string, object>)[name] = Endless;
}

export function count(): number {
  let last = 0;
  for (const value of new Set<number>([1])) {
    last = value;
  }
  return last;
}
