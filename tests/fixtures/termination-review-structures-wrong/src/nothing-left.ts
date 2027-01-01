// A step from nothing gives nothing again: the value gets no lower.
interface Row {
  readonly rowNext: Row | null;
}
export function nullStaysNull(first: Row): number {
  let row: Row | null = first;
  while (true) {
    row = row === null ? null : row.rowNext;
  }
}
export function nullIsGivenOn(row: Row | null): number {
  return nullIsGivenOn(row === null ? null : row.rowNext);
}
export function nullOnTheStack(first: Row): number {
  const stack: (Row | null)[] = [first];
  while (stack.length > 0) {
    const top = stack.pop();
    if (top === undefined) {
      return 1;
    }
    stack.push(top === null ? null : top.rowNext);
  }
  return 0;
}

interface Level {
  readonly levelParts: readonly Level[];
}
export function emptyStaysEmpty(level: Level): number {
  let parts = level.levelParts;
  while (true) {
    const first = parts[0];
    parts = first === undefined ? [] : first.levelParts;
  }
}
