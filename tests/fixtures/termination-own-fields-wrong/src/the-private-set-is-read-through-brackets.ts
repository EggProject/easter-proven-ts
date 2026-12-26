// The private Set is read through brackets.
class Basket {
  private readonly items = new Set<number>([1]);
  public addAll(values: ReadonlySet<number>): void {
    for (const value of values) {
      this.items.add(value + 1);
    }
  }
}
export function f(): void {
  const basket = new Basket();
  basket.addAll(basket["items"]);
}
