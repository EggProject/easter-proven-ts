function first(isDeep: boolean): never {
  if (isDeep) {
    second();
  }
  return undefined as never;
}
function second(): never {
  first(false);
}
export function run(values: Set<number>): number {
  let last = 0;
  for (const value of values) {
    last = value;
    if (value > 0) {
      second();
    } else {
      return 1;
    }
    values.add(value + 1);
  }
  return last;
}
