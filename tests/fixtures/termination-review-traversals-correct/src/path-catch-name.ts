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
      try {
        fail(1);
        return 1;
      } catch (problem) {
        return 2;
      }
    } catch {
      values.add(value + 1);
    }
  }
  return last;
}
