function f(values: number[]): void {
  for (const value of values) {
    if (value > 3) {
      values.splice(0, 1);
    }
  }
}
f([1, 5, 2]);

export {};
