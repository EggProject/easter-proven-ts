const list: number[] = [1];
class Pusher {
  public *[Symbol.iterator](): Generator<number, void, unknown> {
    list.push(1);
    yield 1;
  }
}
export function run(holder: { items: Pusher }): number {
  let a = 0;
  let index = 0;
  while (index < list.length) {
    ({
      items: [a],
    } = holder);
    index++;
  }
  return a;
}
export function go(): number {
  return run({ items: new Pusher() });
}
