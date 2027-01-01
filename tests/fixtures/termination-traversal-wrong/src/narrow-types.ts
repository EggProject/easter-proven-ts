// A type that names only a part of a Set or a Map can stand for the one that is read.
interface Adds {
  add(value: number): unknown;
}

interface Puts {
  set(key: number, value: number): unknown;
}

interface Counts {
  count: number;
}

function copyTo(from: ReadonlySet<number>, to: Adds): void {
  for (const value of from) {
    to.add(value + 1);
  }
}

function copyToPart(from: ReadonlySet<number>, to: Pick<Set<number>, "add">): void {
  for (const value of from) {
    to.add(value + 1);
  }
}

function copyWith(from: ReadonlySet<number>, add: (value: number) => unknown): void {
  for (const value of from) {
    add(value + 1);
  }
}

function putTo(from: ReadonlyMap<number, number>, to: Puts): void {
  for (const [key] of from) {
    to.set(key + 1, 0);
  }
}

// The setter behind count can add an element.
export function countIn(from: ReadonlySet<number>, counter: Counts): void {
  for (const value of from) {
    counter.count = value;
  }
}

export function copiesToItself(): void {
  const all = new Set<number>([1]);
  const both: [Set<number>, Set<number>] = [all, all];
  copyTo(...both);
  copyToPart(...both);
  copyWith(all, all.add.bind(all));
}

export function putsToItself(): void {
  const all = new Map<number, number>([[1, 1]]);
  const both: [Map<number, number>, Map<number, number>] = [all, all];
  putTo(...both);
}
