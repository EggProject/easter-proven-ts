export function run(values: Set<number>, kind: "a" | "b" | undefined): number {
  let last = 0;
  for (const value of values) {
    last = value;
    switch (kind) {
      case "a":
        return 1;
      case "b":
        return 2;
      case undefined:
        return 3;
    }
    values.add(value + 1);
  }
  return last;
}
