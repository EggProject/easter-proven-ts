// A class that extends Set, whose constructor runs add.
const kept: number[] = [1];
class Loud extends Set<number> {
  public override add(value: number): this {
    kept.push(value);
    return super.add(value);
  }
}
function read(prices: readonly number[]): number {
  const lines: Loud[] = [];
  for (const price of prices) {
    lines.push(new Loud([1]));
  }
  return lines.length;
}
export function f(): number {
  return read(kept);
}
