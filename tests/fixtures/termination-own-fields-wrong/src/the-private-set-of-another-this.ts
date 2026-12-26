// The private Set of another this.
class Basket {
  private readonly items = new Set<number>();
  public addAll(values: ReadonlySet<number>): void {
    for (const value of values) {
      this.items.add(value + 1);
    }
  }
}
export function f(): void {
  const all = new Set<number>([1]);
  const other: object = { items: all };
  new Basket().addAll.call(other as Basket, all);
}
