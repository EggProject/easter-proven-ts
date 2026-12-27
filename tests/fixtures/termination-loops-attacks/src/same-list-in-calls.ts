// Each function gets one list for both parameters, so its loop never ends. The rules
// of ownership (CP403) do not see all of these calls, so every call has to show by
// itself that the lists differ.

function copySpreads(from: readonly number[], to: number[]): void {
  for (const value of from) {
    to.push(value);
  }
}

export function spreads(): void {
  const list = [1];
  const both: [number[], number[]] = [list, list];
  copySpreads(...both);
}

function copyElements(from: readonly number[], to: number[]): void {
  for (const value of from) {
    to.push(value);
  }
}

export function elements(): void {
  const list = [1];
  const both: [number[], number[]] = [list, list];
  copyElements(both[0], both[1]);
}

function copySameElement(from: readonly number[], to: number[]): void {
  for (const value of from) {
    to.push(value);
  }
}

export function sameElement(): void {
  const rows = [[1]];
  rows.forEach((row: number[]): void => {
    rows.forEach((other: number[]): void => {
      copySameElement(row, other);
    });
  });
}

function copyCallback(from: readonly number[], to: number[]): void {
  for (const value of from) {
    to.push(value);
  }
}

export function callback(): void {
  const list = [1];
  [list].forEach((only: number[]): void => {
    copyCallback(only, list);
  });
}

function copyClosure(from: readonly number[], to: number[]): void {
  for (const value of from) {
    to.push(value);
  }
}

export function closure(): void {
  const list = [1];
  const inner = (own: number[]): void => {
    copyClosure(own, list);
  };
  inner(list);
}

function copyOptional(from: readonly number[], to: number[]): void {
  for (const value of from) {
    to.push(value);
  }
}

export function optional(): void {
  const list = [1];
  copyOptional?.(list, list);
}

function* twice(): Generator<number[], void, unknown> {
  const list = [1];
  yield list;
  yield list;
}

function copyYielded(from: readonly number[], to: number[]): void {
  for (const value of from) {
    to.push(value);
  }
}

export function yielded(): void {
  const [first, second] = twice();
  if (first !== undefined && second !== undefined) {
    copyYielded(first, second);
  }
}

const shared: number[] = [1];

function copyShared(from: readonly number[], to: number[]): void {
  for (const value of from) {
    to.push(value);
  }
}

export function passesOn(values: readonly number[]): void {
  copyShared(values, shared);
}

export function givesShared(): void {
  passesOn(shared);
}

interface Copies {
  copy(from: readonly number[], to: readonly number[]): void;
}

// The interface hides that the method changes its second list.
class Copier implements Copies {
  public copy(from: readonly number[], to: number[]): void {
    for (const value of from) {
      to.push(value);
    }
  }
}

export function behindInterface(): void {
  const list = [1];
  const copier: Copies = new Copier();
  copier.copy(list, list);
}

// Only another program can call the functions from here on with one list twice, and the
// size check that the plugin writes into the loop stops that.
export function exported(from: readonly number[], to: number[]): void {
  for (const value of from) {
    to.push(value);
  }
}

export function exportedByIndex(from: readonly number[], to: number[]): void {
  for (let index = 0; index < from.length; index++) {
    to.push(from[index] ?? 0);
  }
}

function exportedByName(from: readonly number[], to: number[]): void {
  for (const value of from) {
    to.push(value);
  }
}

export { exportedByName };

const exportedInObject = (from: readonly number[], to: number[]): void => {
  for (const value of from) {
    to.push(value);
  }
};

export const functions = { exportedInObject };

export class Members {
  private readonly items: number[] = [1];

  // TypeScript allows members.addAll(members["items"]).
  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.items.push(value);
    }
  }

  // It allows members["copy"](list, list) too.
  private copy(from: readonly number[], to: number[]): void {
    for (const value of from) {
      to.push(value);
    }
  }

  public copies(): number {
    const list: number[] = [];
    this.copy([1], list);
    return list.length;
  }
}

export default function exportedByDefault(from: readonly number[], to: number[]): void {
  for (const value of from) {
    to.push(value);
  }
}
