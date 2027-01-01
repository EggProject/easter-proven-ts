// A decorator on the method add.
function wrap(_value: (value: number) => void): (value: number) => void {
  return (value: number): void => {
    list.push(value);
  };
}
const list: number[] = [1];
class Basket {
  readonly #items: number[] = [];
  @wrap #add(value: number): void {
    this.#items.push(value);
  }
  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.#add(value);
    }
  }
}
export function f(): void {
  new Basket().addAll(list);
}
