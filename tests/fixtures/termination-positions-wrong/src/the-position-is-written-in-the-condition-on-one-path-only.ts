// The position is written in the condition on one path only.
export function f(text: string, go: boolean): number {
  let position = 0;
  let count = 0;
  while (go || (position = text.indexOf(" ", position + 1)) !== -1) {
    count = 1;
  }
  return count;
}
