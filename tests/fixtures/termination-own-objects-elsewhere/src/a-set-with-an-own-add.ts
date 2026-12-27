// A loop reads fields beside a class of the project that extends Set.
class Counted extends Set<number> {
  public override add(value: number): this {
    return super.add(value + 1);
  }
}
interface Box {
  readonly count: number;
}
export function f(values: number[], box: Box): number {
  let sum = 0;
  for (const value of values) {
    sum = sum + value * box.count;
  }
  return sum;
}
export function g(): number {
  const counted = new Counted();
  counted.add(1);
  return counted.size;
}
