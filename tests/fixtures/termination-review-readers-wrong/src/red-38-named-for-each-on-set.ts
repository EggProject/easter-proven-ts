const all = new Set([1]);
function add(value: number): void {
  all.add(value + 1);
}
function f(): void {
  all.forEach(add);
}
f();

export {};
