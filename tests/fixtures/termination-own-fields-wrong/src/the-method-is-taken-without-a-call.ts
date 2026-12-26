// The method is taken without a call.
class Basket {
  private readonly items = new Set<number>([1]);
  public addAll(values: ReadonlySet<number>): void {
    for (const value of values) {
      this.items.add(value + 1);
    }
  }
}
export function f(all: Set<number>): void {
  const basket = new Basket();
  const run = basket.addAll;
  run.call({ items: all } as unknown as Basket, all);
}
