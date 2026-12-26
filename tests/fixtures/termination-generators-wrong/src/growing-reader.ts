function* elements(all: ReadonlySet<number>): Generator<number, void> {
  for (const item of all) {
    yield item;
  }
}

// The reader adds elements while the generator stands at its yield.
export function readerAdds(): number {
  const own: Set<number> = new Set([1]);
  for (const item of elements(own)) {
    own.add(item + 1);
  }
  return 1;
}

export function forEachAdds(): number {
  const own: Set<number> = new Set([1]);
  own.forEach((item: number): void => {
    own.delete(item);
    own.add(item);
  });
  return 1;
}

export function forEachAddsToArgument(): number {
  const own: Set<number> = new Set([1]);
  own.forEach((item: number, _same: number, all: Set<number>): void => {
    all.add(item + 1);
  });
  return 1;
}

export function mapperAdds(): number[] {
  const own: Set<number> = new Set([1]);
  return Array.from(own, (item: number): number => {
    own.add(item + 1);
    return item;
  });
}

// Whoever gave the set can add to it while this function waits.
export async function callerCanAdd(all: ReadonlySet<number>): Promise<number> {
  let last = 0;
  for (const item of all) {
    last = item;
    await Promise.resolve();
  }
  return last;
}
