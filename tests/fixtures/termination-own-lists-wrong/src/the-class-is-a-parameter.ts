// The class is a parameter.
const kept: number[] = [1];
class Line {
  public constructor() {}
}
class Loud extends Line {
  public constructor() {
    super();
    kept.push(1);
  }
}
function read(prices: readonly number[], made: typeof Line): number {
  const lines: Line[] = [];
  for (const price of prices) {
    lines.push(new made());
  }
  return lines.length;
}
export function f(): number {
  return read(kept, Loud);
}
