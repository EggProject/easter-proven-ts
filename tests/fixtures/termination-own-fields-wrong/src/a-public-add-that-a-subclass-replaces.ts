// A public add that a subclass replaces.
const list: number[] = [1];
class Basket {
  readonly #items: number[] = [];
  public add(value: number): void {
    this.#items.push(value);
  }
  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.add(value);
    }
  }
}
class Loud extends Basket {
  public override add(value: number): void {
    list.push(value);
  }
}
export function f(): void {
  new Loud().addAll(list);
}
