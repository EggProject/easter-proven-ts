// A class that extends it.
class Basket {
  private readonly items = new Set<number>([1]);
  public addAll(values: ReadonlySet<number>): void {
    for (const value of values) {
      this.items.add(value + 1);
    }
  }
}
export class Open extends Basket {}
