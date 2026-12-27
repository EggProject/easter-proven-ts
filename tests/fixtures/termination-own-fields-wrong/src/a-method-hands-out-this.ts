// A method hands out this.
class Basket {
  private readonly items = new Set<number>([1]);
  public self(): this {
    return this;
  }
  public addAll(values: ReadonlySet<number>): void {
    for (const value of values) {
      this.items.add(value + 1);
    }
  }
}
export function f(): object {
  const basket = new Basket();
  return basket.self();
}

// The program itself gives the list.
export function give(basket: Basket): void {
  basket.addAll(basket["items"]);
}
