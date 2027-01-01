function fail(value: number): number {
  if (value > 0) {
    throw new Error("no");
  }
  return value;
}
export function run(values: Set<number>): number {
  let last = 0;
  for (const value of values) {
    last = value;
    try {
      const list: number[] = [1];
      for (list[fail(1)] of list) {
        return 1;
      }
      return 2;
    } catch {
      values.add(value + 1);
    }
  }
  return last;
}
