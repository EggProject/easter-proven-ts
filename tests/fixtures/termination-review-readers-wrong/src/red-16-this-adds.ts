function add(this: number[], value: number): void {
  this.push(value);
}
function f(values: number[]): void {
  for (const value of values) {
    add.call(values, value);
  }
}
f([1]);

export {};
