// A callback gets a field with a hash.
export class Basket {
  readonly #items: number[] = [1];
  public each(run: (value: number, index: number, all: number[]) => void): void {
    this.#items.forEach(run);
  }
  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.#items.push(value);
    }
  }
}
