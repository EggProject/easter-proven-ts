// A method with a hash adds.
export class Basket {
  readonly #items: number[] = [];
  #add(value: number): void {
    this.#items.push(value);
  }
  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.#add(value);
    }
  }
  public count(): number {
    return this.#items.length;
  }
}
