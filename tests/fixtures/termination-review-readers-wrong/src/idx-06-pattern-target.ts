function* read(list: number[]): Generator<number> {
  for (let index = 0; index < list.length; index++) {
    yield list[index] ?? 0;
  }
}
const kept: { size: number[] } = { size: [1, 2] };
function all(): void {
  for (kept.size[kept.size.length] of read(kept.size)) {
  }
}
all();

export {};
