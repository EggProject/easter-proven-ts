// `private` is a rule of TypeScript only: another program can replace such a method, with an
// index or in a subclass, and its method can add to the list that is read.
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

  public addByIndex(values: readonly number[]): void {
    for (let index = 0; index < values.length; index++) {
      this.add(values[index] ?? 0);
    }
  }

  public list(): string {
    return this.#items.join(",");
  }
}
