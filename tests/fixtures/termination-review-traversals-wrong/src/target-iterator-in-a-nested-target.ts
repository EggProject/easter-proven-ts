const list: number[] = [1];
class Pusher {
  public *[Symbol.iterator](): Generator<number, void, unknown> {
    list.push(1);
    yield 1;
  }
}
export function run(holder: { items: Pusher }): number {
  let a = 0;
  let total = 0;
  for (const value of list) {
    ({
      items: [a],
    } = holder);
    total = value + a;
  }
  return total;
}
export function go(): number {
  return run({ items: new Pusher() });
}
