export function lastPlace(): number {
  const filled: number[] = [];
  let last: number = 0;
  while (filled.length < 3) {
    filled.push(1);
    filled[last] = 0;
    last = filled.length - 1;
  }
  return filled.length;
}

export function fromParameter(key: number): void {
  const filled: number[] = [];
  while (filled.length < 3) {
    filled.push(1);
    filled[Math.floor(key)] = 0;
  }
}
