// A Set holds objects of a class whose constructor makes the list longer that the loop reads.
const shared: number[] = [1];
class Line {
  public constructor(public readonly price: number) {
    shared.push(price);
  }
}
export function collect(): number {
  const lines = new Set<Line>();
  for (const price of shared) {
    lines.add(new Line(price));
  }
  return lines.size;
}
