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
      const list: { code?: number }[] = [{}];
      for (const { code = fail(1) } of list) {
        return code;
      }
      return 2;
    } catch {
      values.add(value + 1);
    }
  }
  return last;
}
