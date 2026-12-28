// Two functions that add to another list than the one that they read, through a function and
// through a method of the class.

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
