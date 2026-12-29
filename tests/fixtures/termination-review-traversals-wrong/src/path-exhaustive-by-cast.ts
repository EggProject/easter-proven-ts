const kind = "c" as string as "a" | "b";
export function run(values: Set<number>): number {
  let last = 0;
  for (const value of values) {
    last = value;
    switch (kind) {
      case "a":
        return 1;
      case "b":
        return 2;
    }
    values.add(value + 1);
  }
  return last;
}
