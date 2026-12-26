export function lastOfSet(all: ReadonlySet<number>): number {
  let last = 0;
  for (const item of all) {
    last = item;
  }
  return last;
}

export function lastOfMap(all: ReadonlyMap<string, number>): number {
  let last = 0;
  for (const [key, value] of all) {
    last = value + key.length;
  }
  return last;
}

// The key is there already: set changes its value and adds no entry.
export function doublesEveryValue(all: Map<string, number>): void {
  for (const [key, value] of all) {
    all.set(key, value * 2);
  }
}

export function addsPresentElement(): number {
  const all: Set<number> = new Set([1, 2, 3]);
  let last = 0;
  for (const item of all) {
    all.add(item);
    last = item;
  }
  return last;
}

export function deletesLargeElements(all: Set<number>): void {
  for (const item of all) {
    if (item > 3) {
      all.delete(item);
    }
  }
}

export function fillsAnotherSet(all: ReadonlySet<number>): Set<number> {
  const found: Set<number> = new Set();
  for (const item of all) {
    found.add(item + 1);
  }
  return found;
}

export function fillsAnotherArray(all: readonly number[]): number[] {
  const found: number[] = [];
  for (const item of all) {
    found.push(item + 1);
  }
  return found;
}

export function doublesInPlace(list: number[]): void {
  for (const [index, value] of list.entries()) {
    list[index] = value * 2;
  }
}
