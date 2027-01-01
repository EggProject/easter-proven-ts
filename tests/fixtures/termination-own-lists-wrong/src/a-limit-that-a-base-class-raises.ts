// A limit that a base class raises.
let limit = 3;
class Item {
  public constructor() {
    limit += 1;
  }
}
class Line extends Item {
  public readonly name: string = "a";
}
export function f(): number {
  let count = 0;
  for (let index = 0; index < limit; index++) {
    new Line();
    count = 1;
  }
  return count;
}
