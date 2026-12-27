// A field with a hash is returned.
export class Basket {
  readonly #items: number[] = [1];
  public all(): number[] {
    return this.#items;
  }
  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.#items.push(value);
    }
  }
}
