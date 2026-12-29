function* read(list: (number | undefined)[][]): Generator<number, void> {
  for (const [first = list.length] of list) {
    yield first;
  }
}
export const all = (): number[] => [...read([[]])];
