function f(values: number[]): void {
  for (const value of values) {
    values.splice(0, 1, value, value);
  }
}
f([1, 5, 2]);

export {};
