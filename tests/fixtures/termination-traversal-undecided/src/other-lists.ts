// These functions end, and the plugin does not prove it yet: while a list from outside
// is read, a call on every object that the function did not make counts as code that can
// add an element. The rules for loops prove the same functions written with an index.

// Every call shows that the two lists are different ones.
function copy(values: readonly number[], target: number[]): void {
  for (const value of values) {
    target.push(value);
  }
}

export function joins(values: readonly number[]): number {
  const all: number[] = [];
  copy(values, all);
  copy([1, 2], all);
  return all.length;
}

// Nothing outside of the class ever holds the list of the private field.
export class Basket {
  readonly #items: number[] = [];

  private add(value: number): void {
    this.#items.push(value);
  }

  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.add(value);
    }
  }
}
