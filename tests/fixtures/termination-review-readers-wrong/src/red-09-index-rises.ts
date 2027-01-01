function f(values: number[]): void {
  let index = 1;
  for (const value of values) {
    values[index] = value;
    index += 1;
  }
}
f([1]);

export {};
