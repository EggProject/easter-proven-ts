const list: number[] = [1];
class Pusher {
  public *[Symbol.iterator](): Generator<number, void, unknown> {
    list.push(1);
    yield 1;
  }
}
class Getter {
  public get item(): number {
    list.push(1);
    return 1;
  }
}
export function run(): number {
  let a = 0;
  let total = 0;
  for (const value of list) {
    ({
      items: [a],
    } = { items: new Pusher() } as any);
    total = value + a;
  }
  return total;
}
