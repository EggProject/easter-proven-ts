function stop(): never {
  return undefined as never;
}
export function run(values: Set<number>): number {
  let last = 0;
  for (const value of values) {
    last = value;
    if (value > 0) {
      stop();
    } else {
      return 1;
    }
    values.add(value + 1);
  }
  return last;
}
