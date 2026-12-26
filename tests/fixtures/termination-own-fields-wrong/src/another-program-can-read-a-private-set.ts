// Another program can read a private Set.
export class Basket {
  private readonly items = new Set<number>();
  public addAll(values: ReadonlySet<number>): void {
    for (const value of values) {
      this.items.add(value + 1);
    }
  }
}
