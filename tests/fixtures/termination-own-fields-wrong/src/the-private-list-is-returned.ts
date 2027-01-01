// The private list is returned.
class Basket {
  private readonly items = new Set<number>([1]);
  public all(): Set<number> {
    return this.items;
  }
  public addAll(values: ReadonlySet<number>): void {
    for (const value of values) {
      this.items.add(value + 1);
    }
  }
}
export function f(): void {
  const basket = new Basket();
  basket.addAll(basket.all());
}
