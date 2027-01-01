// A field with a hash gets the list.
export class Basket {
  #items: number[] = [1];
  public addAll(values: number[]): void {
    this.#items = values;
    for (const value of values) {
      this.#items.push(value);
    }
  }
}
