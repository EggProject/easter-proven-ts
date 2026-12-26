// A field with a hash gets what the method reads.
export class Basket {
  readonly #items: number[] = [];
  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.#items.push(value);
    }
  }
  public count(): number {
    return this.#items.length;
  }
}
