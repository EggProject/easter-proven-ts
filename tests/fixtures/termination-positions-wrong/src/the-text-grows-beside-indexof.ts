// The text grows beside indexOf.
export function f(start: string): number {
  let text = start;
  let position = text.indexOf(" ");
  while (position !== -1) {
    text += " ";
    position = text.indexOf(" ", position + 1);
  }
  return 1;
}
