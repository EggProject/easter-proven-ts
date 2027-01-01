// A limit that a field initializer raises.
let limit = 3;
class Line {
  public readonly at: number = limit++;
}
export function f(): number {
  let count = 0;
  for (let index = 0; index < limit; index++) {
    new Line();
    count = 1;
  }
  return count;
}
