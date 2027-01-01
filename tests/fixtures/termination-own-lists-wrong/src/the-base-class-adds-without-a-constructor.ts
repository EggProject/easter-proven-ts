// The base class adds, without a constructor.
const kept: number[] = [1];
class Item {
  public constructor() {
    kept.push(1);
  }
}
class Line extends Item {}
function read(prices: readonly number[]): number {
  const lines: Line[] = [];
  for (const price of prices) {
    lines.push(new Line());
  }
  return lines.length;
}
export function f(): number {
  return read(kept);
}
