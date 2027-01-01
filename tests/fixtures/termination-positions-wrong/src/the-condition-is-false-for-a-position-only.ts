// The condition is false for a position only.
export function f(text: string): number {
  let count = 0;
  let position = text.indexOf(" ");
  while (position > -2) {
    count = 1;
    position = text.indexOf(" ", position + 1);
  }
  return count;
}
