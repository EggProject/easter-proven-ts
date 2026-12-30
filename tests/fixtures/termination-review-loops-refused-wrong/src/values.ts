export function runCapturedCounterWrong(): number {
  let index: number = 0;
  const back: () => void = (): void => { const inner: () => number = (): number => { let index: number = 0; index += 1; return index; }; index = inner() - 1; };
  while (index < 10) { index += 1; back(); }
  return index;
}

export function runCapturedListWrong(): number {
  const values: number[] = [1];
  const grow: () => void = (): void => { const other: () => void = (): void => { const values: number[] = []; values.push(1); }; other(); values.push(1); };
  let count: number = 0;
  for (let index: number = 0; index < values.length; index += 1) { grow(); count = 1; }
  return count;
}

export function runChoiceMovesWrong(first: number[]): void {
  let up: boolean = false;
  const second: number[] = [1, 2];
  for (let index: number = 0; index < (up ? first : second).length; index += 1) { up = !up; (up ? second : first).push(1); }
}

export function runFallbackGrowsWrong(names: readonly number[] | undefined, other: number[]): void {
  for (let index: number = 0; index < (names ?? other).length; index += 1) { other.push(index); }
}

export function runRowIndexMovesWrong(): number {
  const rows: number[][] = [];
  for (let fill: number = 0; fill < 5; fill += 1) { rows.push([1, 2, 3, 4, 5, 6, 7]); }
  let row: number = 0;
  let count: number = 0;
  for (let index: number = 0; index < rows[(row + 1) % 5]!.length; index += 1) { row = (row + 1) % 5; index -= 1; count = 1; }
  return count;
}
