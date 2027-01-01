// A private Set of an object that stays here.
class Basket {
  private readonly items = new Set<number>([1]);
  public addAll(values: ReadonlySet<number>): void {
    for (const value of values) {
      this.items.add(value + 1);
    }
  }
  public count(): number {
    return this.items.size;
  }
}
export function f(values: ReadonlySet<number>): number {
  const basket = new Basket();
  basket.addAll(values);
  return basket.count();
}
