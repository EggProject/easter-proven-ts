// A field with a hash is an argument.
export class Basket {
  readonly #items: number[] = [1];
  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.#items.push(value);
    }
  }
  public twice(): void {
    this.addAll(this.#items);
  }
}
