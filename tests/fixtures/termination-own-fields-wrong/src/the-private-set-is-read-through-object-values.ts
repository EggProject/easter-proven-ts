// The private Set is read through Object.values.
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
  const found = Object.values(basket) as Set<number>[];
  const first = found[0];
  if (first !== undefined) {
    basket.addAll(first);
  }
}
