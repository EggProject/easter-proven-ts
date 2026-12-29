function* read(list: number[]): Generator<number> {
  for (let index = 0; index < list.length; index++) {
    yield list[index] ?? 0;
  }
}
const kept: number[] = [1, 2];
function keep(value: number): void {
  kept.push(value);
}
function all(): void {
  for (const value of read(kept)) {
    keep(value);
  }
}
all();

export {};
