// A limit that a constructor raises.
let limit = 3;
class Line {
  public constructor() {
    limit += 1;
  }
}
export function f(): number {
  let count = 0;
  for (let index = 0; index < limit; index++) {
    new Line();
    count = 1;
  }
  return count;
}
