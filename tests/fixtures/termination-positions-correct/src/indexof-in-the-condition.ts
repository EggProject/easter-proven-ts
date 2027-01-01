// IndexOf in the condition.
export function f(text: string): number {
  let position = -1;
  let count = 0;
  while ((position = text.indexOf(" ", position + 1)) !== -1) {
    count = position;
  }
  return count;
}
