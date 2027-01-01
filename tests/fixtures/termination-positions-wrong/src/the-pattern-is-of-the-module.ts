// The pattern is of the module.
const pattern = /a/gu;
export function back(): void {
  pattern.lastIndex = 0;
}
export function f(text: string, run: () => void): string {
  let last = "";
  for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) {
    last = found[0];
    run();
  }
  return last;
}
