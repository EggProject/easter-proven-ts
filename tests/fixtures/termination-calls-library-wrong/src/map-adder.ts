class Prices extends Map<string, number> {
  override set(name: string, price: number): this {
    new Prices([[name, price]]);
    return super.set(name, price);
  }
}
export function f(): Prices {
  return new Prices([["tea", 1]]);
}
