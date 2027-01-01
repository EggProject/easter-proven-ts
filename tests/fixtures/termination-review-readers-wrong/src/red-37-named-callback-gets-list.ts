function add(value: number, index: number, list: number[]): void {
  list.push(value);
}
function f(values: number[]): void {
  for (const value of values) {
    [value].forEach((other: number): void => {
      add(other, 0, values);
    });
  }
}
f([1]);

export {};
