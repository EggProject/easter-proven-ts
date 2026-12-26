// A Set with a hash.
export class Basket {
  readonly #items = new Set<number>();
  #add(value: number): void {
    this.#items.add(value * 2);
  }
  public addAll(values: ReadonlySet<number>): void {
    for (const value of values) {
      this.#add(value);
    }
  }
  public count(): number {
    return this.#items.size;
  }
}
