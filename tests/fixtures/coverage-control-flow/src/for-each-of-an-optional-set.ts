export function last(values: ReadonlySet<number> | undefined): number {
  let found = 0;
  values?.forEach((value: number): void => {
    found = value;
  });
  return found;
}

// The callback of a Set also gets the elements that it adds.
export function filledWrong(isMissing: boolean): void {
  const values: Set<number> | undefined = isMissing ? undefined : new Set([1]);
  values?.forEach((value: number): void => {
    values.add(value + 1);
  });
}
