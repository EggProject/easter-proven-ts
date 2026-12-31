export function* onlyReadOutside(values: readonly number[]): Generator<number, void> {
  for (const value of values) {
    if (value !== 1) {
      yield value;
    }
  }
}

export function* readInside(values: readonly number[]): Generator<number, void> {
  for (const value of values) {
    yield value;
  }
}

export function readWrong(): void {
  const list: number[] = [2];
  for (const value of readInside(list)) {
    list.push(value);
  }
}
