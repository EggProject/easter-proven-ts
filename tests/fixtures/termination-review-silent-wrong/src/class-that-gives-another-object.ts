// The constructor gives an object that is no list, although its class extends Array.
class Fake extends Array<number> {
  readonly extra: number = 1;
  constructor() {
    super();
    return { length: Infinity } as unknown as Fake;
  }
}
export function walk(): number {
  const list = new Fake();
  let count = 0;
  for (let index = 0; index < list.length; index++) {
    count += 1;
  }
  return count;
}
