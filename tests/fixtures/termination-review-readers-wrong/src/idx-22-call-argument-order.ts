function* read(list: number[]): Generator<number> {
  for (let index = 0; index < list.length; index++) {
    yield list[index] ?? 0;
  }
}
class Grower {
  list: number[] = [1, 2];
  all(): void {
    for (const value of read(this.list)) {
      this.list.push(value);
    }
  }
}
new Grower().all();

export {};
