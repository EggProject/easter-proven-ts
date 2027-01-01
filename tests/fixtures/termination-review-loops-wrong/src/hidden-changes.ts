// The body of a function stands behind its overloads.
const shared: number[] = [1];

function each(list: number[]): void;
function each(list: number[]): void {
  for (const one of list) {
    shared.push(one);
  }
}

export function listOfModule(): void {
  each(shared);
}

export class Queue {
  readonly #all: Set<number> = new Set<number>([1]);

  #grow(value: number): void;
  #grow(value: number): void {
    this.#all.add(value);
  }

  public drain(): void {
    for (const value of this.#all) {
      this.#grow(value + 1);
    }
  }
}

// A type without the operations of a list hides that the object is one.
interface Sink {
  push(value: number): unknown;
}

export function behindInterface(): void {
  const queue: number[] = [1];
  while (queue.length > 0) {
    queue.pop();
    (queue as Sink).push(1);
  }
}

// The elements of the Map are not the ones that the function has made.
type Level = Map<string, Level>;

export function elementOfMap(given: Level): void {
  const root: Level = new Map<string, Level>();
  let current: Level = root;
  root.set("a", given);
  current = root.get("a") ?? root;
  for (const key of given.keys()) {
    current.set(key + "x", new Map<string, Level>());
  }
}

// The method of the class gets another function, which can do everything.
type Add = (value: number) => void;

export class Replaced {
  public sum: number = 0;

  public add(value: number): void {
    this.sum = value;
  }

  public replace(add: Add): void {
    this.add = add;
  }

  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.add(value);
    }
  }
}

export class Assigned {
  public sum: number = 0;

  public add(value: number): void {
    this.sum = value;
  }

  public replace(add: Add): void {
    Object.assign(this, { add });
  }

  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.add(value);
    }
  }
}

// The search has to answer for a pattern in a loop, where no value stands at the declaration.
export function restOfElement(lists: number[][]): void {
  let queue: number[] = [1];
  for (const [, ...rest] of lists) {
    while (queue.length > 0) {
      queue = rest;
    }
  }
}

// Whether the loop runs is decided in front of the call, so nothing shows that it is endless.
function check(value: number): void {
  if (value > 5) {
    throw new Error("The value is too large.");
  }
}

export function inCallback(list: readonly number[], value: number): void {
  check(value);
  list.forEach((): void => {
    while (value > 6) {}
  });
}
