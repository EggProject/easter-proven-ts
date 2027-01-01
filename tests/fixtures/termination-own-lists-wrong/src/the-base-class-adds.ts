// The base class adds.
const kept: number[] = [1];
class Item {
  public constructor() {
    kept.push(1);
  }
}
class Line extends Item {
  public constructor(public readonly price: number) {
    super();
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
