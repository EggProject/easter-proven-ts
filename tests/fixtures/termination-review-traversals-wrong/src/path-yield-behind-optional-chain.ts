export function* step(list?: {
  add(value: number | undefined): void;
}): Generator<number, void, number | undefined> {
  while (true) {
    list?.add(yield 1);
  }
}
export function run(): number {
  for (const value of step()) {
    return value;
  }
  return 0;
}
