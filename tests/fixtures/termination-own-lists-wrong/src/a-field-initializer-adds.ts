// A field initializer adds.
const kept: number[] = [1];
class Line {
  public readonly count: number = kept.push(1);
}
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
