function f(values: number[]): void {
  for (const value of values) {
    if (value > 3) {
      values.length = 0;
    }
    if (value < 0) {
      values.length -= 1;
    }
    if (value === 0) {
      values.length = 5;
    }
  }
}
f([1, 5, 0]);

export {};
