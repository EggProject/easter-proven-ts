function f(values: number[]): void {
  for (const value of values) {
    values[4] = value;
    values.length = 2;
  }
}
f([1]);

export {};
