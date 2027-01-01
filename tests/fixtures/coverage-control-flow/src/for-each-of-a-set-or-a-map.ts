export function last(values: ReadonlySet<number> | ReadonlyMap<number, number>): number {
  let found = 0;
  values.forEach((value: number): void => {
    found = value;
  });
  return found;
}

export function filledWrong(hasNames: boolean): void {
  const one: Set<number> = new Set([1]);
  const values: Set<number> | Map<number, number> = hasNames ? new Map([[1, 1]]) : one;
  values.forEach((value: number): void => {
    one.add(value + 1);
  });
}
