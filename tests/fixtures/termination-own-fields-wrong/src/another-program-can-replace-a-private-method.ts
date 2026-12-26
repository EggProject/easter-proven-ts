// Another program can replace a private method.
export class Basket {
  readonly #items: number[] = [];
  private add(value: number): void {
    this.#items.push(value);
  }
  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.add(value);
    }
  }
}
