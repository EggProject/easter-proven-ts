// A generator hands out a field with a hash.
export class Basket {
  readonly #items: number[] = [1];
  public *all(): Generator<number[], void> {
    yield this.#items;
  }
  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.#items.push(value);
    }
  }
}
