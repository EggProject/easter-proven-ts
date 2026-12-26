// A method with a hash adds over an index.
export class Basket {
  readonly #items: number[] = [];
  #add(value: number): void {
    this.#items.push(value);
  }
  public addAll(values: readonly number[]): void {
    for (let index = 0; index < values.length; index++) {
      this.#add(values[index] ?? 0);
    }
  }
  public count(): number {
    return this.#items.length;
  }
}
