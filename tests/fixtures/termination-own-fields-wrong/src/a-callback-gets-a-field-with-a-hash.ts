// A callback gets a field with a hash.
export class Basket {
  readonly #items: number[] = [1];
  public each(run: (value: number, index: number, all: number[]) => void): void {
    this.#items.forEach(run);
  }
  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.#items.push(value);
    }
  }
}

// The program itself gives the list.
export function give(basket: Basket): void {
  basket.each((_value: number, _index: number, all: number[]): void => {
    basket.addAll(all);
  });
}
