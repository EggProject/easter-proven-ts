// The constructor adds to the list that is read.
const kept: number[] = [1];
class Line {
  public constructor(public readonly price: number) {
    kept.push(price);
  }
}
function read(prices: readonly number[]): number {
  const lines: Line[] = [];
  for (const price of prices) {
    lines.push(new Line(price));
  }
  return lines.length;
}
export function f(): number {
  return read(kept);
}
