// Another object of the class.
export class Basket {
  readonly #items: number[] = [1];
  public addFrom(other: Basket): void {
    for (const value of other.#items) {
      this.#items.push(value);
    }
  }
}
