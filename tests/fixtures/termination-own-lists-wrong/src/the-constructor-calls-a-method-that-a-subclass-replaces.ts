// The constructor calls a method that a subclass replaces.
const kept: number[] = [1];
class Item {
  public constructor() {
    this.start();
  }
  public start(): void {}
}
class Line extends Item {
  public override start(): void {
    kept.push(1);
  }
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
