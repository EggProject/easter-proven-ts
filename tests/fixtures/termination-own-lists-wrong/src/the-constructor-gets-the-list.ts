// The constructor gets the list.
class Line {
  public constructor(list: number[]) {
    list.push(1);
  }
}
export function f(prices: number[]): number {
  const lines: Line[] = [];
  for (const price of prices) {
    lines.push(new Line(prices));
  }
  return lines.length;
}
