class Amounts extends Set<number> {}

export function last(): number {
  const amounts: Amounts = new Amounts([1]);
  let found = 0;
  amounts.forEach((value: number): void => {
    found = value;
  });
  return found;
}

export function filledWrong(): void {
  const amounts: Amounts = new Amounts([1]);
  amounts.forEach((value: number): void => {
    amounts.add(value + 1);
  });
}
