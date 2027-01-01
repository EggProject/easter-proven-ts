// New objects.
class Line {
  public constructor(public readonly price: number) {}
}
export function f(prices: readonly number[]): Line[] {
  const lines: Line[] = [];
  for (const price of prices) {
    lines.push(new Line(price));
  }
  return lines;
}
