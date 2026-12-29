function f(other: readonly number[], visit: (value: number) => void): void {
  const values: number[] = [1, 2];
  if (values === other || !values || values instanceof Set) {
    return;
  }
  for (const value of values) {
    visit(value);
  }
}
f([1], (value: number): void => {
  console.log(value);
});

export {};
