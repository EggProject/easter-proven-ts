function f(values: number[]): void {
  for (const value of values) {
    [values.length = 0] = [values.length + 1];
  }
}
f([1]);

export {};
