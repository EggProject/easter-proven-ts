interface Source {
  readonly value: number;
}
function* zeros(): Generator<number, void> {
  for (;;) {
    yield 0;
  }
}
function* digits(): Generator<number, void> {
  let digit = 0;
  for (;;) {
    yield digit;
    digit = (digit + 1) % 10;
  }
}
export function program(): void {
  new Set<number>([0]).forEach((value: number, key: number, all: Set<number>): void => {
    all.delete(value);
    all.add(value);
  });
}
