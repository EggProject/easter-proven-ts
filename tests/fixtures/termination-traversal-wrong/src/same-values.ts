// Every call gives the same collection twice, and no rule about calls says so: each traversal never ends.
export function copySet(from: ReadonlySet<number>, to: Set<number>): void {
  for (const value of from) {
    to.add(value + 1);
  }
}

export function copyMap(from: ReadonlyMap<number, number>, to: Map<number, number>): void {
  for (const [key] of from) {
    to.set(key + 1, 1);
  }
}

export function copyByForEach(from: ReadonlySet<number>, to: Set<number>): void {
  from.forEach((value: number): void => {
    to.add(value + 1);
  });
}

export function throughSpread(): void {
  const all = new Set<number>([1]);
  const both: [Set<number>, Set<number>] = [all, all];
  copySet(...both);
}

export function throughSpreadOfMaps(): void {
  const all = new Map<number, number>([[1, 1]]);
  const both: [Map<number, number>, Map<number, number>] = [all, all];
  copyMap(...both);
}

export function throughCallbacks(): void {
  const rows = [new Set<number>([1])];
  rows.forEach((row: Set<number>): void => {
    rows.forEach((other: Set<number>): void => {
      copySet(row, other);
    });
  });
}

function* twice(): Generator<Set<number>, void, unknown> {
  const all = new Set<number>([1]);
  yield all;
  yield all;
}

export function throughGenerator(): void {
  const [first, second] = twice();
  if (first !== undefined && second !== undefined) {
    copySet(first, second);
  }
}

interface Holder {
  readonly all: Set<number>;
}

export function copyFields(from: Holder, to: Holder): void {
  for (const value of from.all) {
    to.all.add(value + 1);
  }
}

export function throughFields(): void {
  const all = new Set<number>([1]);
  const both: [Holder, Holder] = [{ all }, { all }];
  copyFields(...both);
}

function* read(all: ReadonlySet<number>): Generator<number, void, unknown> {
  for (const value of all) {
    yield value;
  }
}

export function copyFromGenerator(from: Set<number>, to: Set<number>): void {
  for (const value of read(from)) {
    to.add(value + 1);
  }
}

class Log {
  private readonly all = new Set<number>([1]);

  public addFrom(other: Log): void {
    for (const value of other.all) {
      this.all.add(value + 1);
    }
  }
}

export function throughPrivateField(): void {
  const log = new Log();
  const one: [Log] = [log];
  log.addFrom(...one);
}
