// The object goes into a list.
class Basket {
  private readonly items = new Set<number>([1]);
  public addAll(values: ReadonlySet<number>): void {
    for (const value of values) {
      this.items.add(value + 1);
    }
  }
}
export function f(): Basket[] {
  const basket = new Basket();
  return [basket];
}
