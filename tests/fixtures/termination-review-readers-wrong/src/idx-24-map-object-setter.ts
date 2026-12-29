const kept: number[] = [1, 2];
function* read(): Generator<number> {
  for (let index = 0; index < kept.length; index++) {
    yield kept[index] ?? 0;
  }
}
const target = {
  set value(next: number) {
    kept.push(next);
  },
};
function all(): void {
  for (target.value of read()) {
  }
}
all();

export {};
