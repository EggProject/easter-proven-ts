function* read(list: number[]): Generator<number[]> {
  for (let index = 0; index < list.length; index++) {
    yield [];
  }
}
function all(list: number[]): void {
  for (const [value = list.push(1)] of read(list)) {
    if (value < 0) {
      console.log(value);
    }
  }
}
all([1, 2]);

export {};
