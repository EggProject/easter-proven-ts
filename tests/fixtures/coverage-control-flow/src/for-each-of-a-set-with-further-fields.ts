export function last(values: ReadonlySet<number> & { readonly name?: string }): number {
  let found = 0;
  values.forEach((value: number): void => {
    found = value;
  });
  return found;
}

export function filledWrong(): void {
  const values: Set<number> & { readonly name?: string } = new Set([1]);
  values.forEach((value: number): void => {
    values.add(value + 1);
  });
}
