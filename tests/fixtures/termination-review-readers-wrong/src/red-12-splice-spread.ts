function f(values: number[], rest: [number, number, number, number]): void {
  for (const value of values) {
    values.splice(...rest);
  }
}
f([1, 5, 2], [0, 1, 2, 2]);

export {};
