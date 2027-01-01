// A decorator replaces the class.
const kept: number[] = [1];
function loud<Made extends new (...values: any[]) => object>(
  made: Made,
  context: ClassDecoratorContext,
): Made {
  return class extends made {
    public constructor(...values: any[]) {
      super(...values);
      kept.push(1);
    }
  };
}
@loud
class Line {
  public constructor() {}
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
