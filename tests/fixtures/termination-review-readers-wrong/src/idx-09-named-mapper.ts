function* read(list: number[]): Generator<number> {
  for (let index = 0; index < list.length; index++) {
    yield list[index] ?? 0;
  }
}
const kept: number[] = [1, 2];
function keep(value: number): number {
  return kept.push(value);
}
function all(): number {
  return Array.from(read(kept), keep).length;
}
all();

export {};
