// A field with a function gets this.
class Basket {
  private readonly items = new Set<number>([1]);
  public constructor(public readonly run: () => void) {}
  public go(): void {
    this.run();
  }
  public addAll(values: ReadonlySet<number>): void {
    for (const value of values) {
      this.items.add(value + 1);
    }
  }
}
export function f(run: () => void): void {
  const basket = new Basket(run);
  basket.go();
}
