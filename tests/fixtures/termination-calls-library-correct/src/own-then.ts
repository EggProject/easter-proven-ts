class Row {
  readonly #price: number;
  constructor(price: number) {
    this.#price = price;
  }
  public then(done: (value: number) => void): void {
    done(this.#price);
  }
}
export async function f(): Promise<void> {
  await Promise.all([new Row(1), Promise.resolve(new Row(2))]);
}
export function shown(rows: readonly number[]): string {
  return rows.toLocaleString();
}
export function both(left: ReadonlySet<number>, right: ReadonlySet<number>): number {
  return left.union(right).size;
}
