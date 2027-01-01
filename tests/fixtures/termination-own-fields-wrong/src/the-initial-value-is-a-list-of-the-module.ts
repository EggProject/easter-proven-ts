// The initial value is a list of the module.
const shared: number[] = [1];
export class Basket {
  readonly #items: number[] = shared;
  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.#items.push(value);
    }
  }
}
export function f(): void {
  new Basket().addAll(shared);
}
