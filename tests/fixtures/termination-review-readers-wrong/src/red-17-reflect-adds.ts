function add(list: number[], value: number): void {
  list.push(value);
}
function f(values: number[]): void {
  for (const value of values) {
    Reflect.apply(add, undefined, [values, value]);
  }
}
f([1]);

export {};
