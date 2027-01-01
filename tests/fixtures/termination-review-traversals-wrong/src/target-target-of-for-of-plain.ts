const list: number[] = [1];
class Pusher {
  public *[Symbol.iterator](): Generator<number, void, unknown> {
    list.push(1);
    yield 1;
  }
}
export function run(holders: readonly [Pusher][]): number {
  let a = 0;
  for (const value of list) {
    for ([[a]] of holders) {
      void value;
    }
  }
  return list.length;
}
export function go(): number {
  return run([[new Pusher()]]);
}
