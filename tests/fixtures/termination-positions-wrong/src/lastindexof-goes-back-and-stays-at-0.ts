// LastIndexOf goes back and stays at 0.
export function f(text: string): number {
  let count = 0;
  let position = text.lastIndexOf(" ");
  while (position !== -1) {
    count = 1;
    position = text.lastIndexOf(" ", position - 1);
  }
  return count;
}
