export function runAll(steps: readonly (() => void)[]): void {
  let index: number = 0;
  while (index < 3) {
    steps[(index = 0)]!();
    index += 1;
  }
}
