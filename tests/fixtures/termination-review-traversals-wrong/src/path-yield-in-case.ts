export function* step(): Generator<number, void, number | undefined> {
  while (true) {
    switch (0 as number) {
      case 0:
        break;
      case yield 1:
        break;
    }
  }
}
export function run(values: Set<number>): Iterable<number> {
  for (const value of step()) {
    return values;
  }
  return values;
}
