export function* step(list: number[]): Generator<number, void, number | undefined> {
  let first = 0;
  while (true) {
    [list[(yield 1) ?? 0], first = 0] = [1, 2];
  }
}
export function run(): number {
  for (const value of step([])) {
    return value;
  }
  return 0;
}
