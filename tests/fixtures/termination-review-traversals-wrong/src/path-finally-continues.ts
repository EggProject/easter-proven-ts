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
      return 1;
    } finally {
      values.add(value + 1);
      continue;
    }
  }
  return last;
}
