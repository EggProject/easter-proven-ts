// A function moves the position back.
export function f(text: string): number {
  let position = text.indexOf(" ");
  const back = (): void => {
    position = 0;
  };
  while (position !== -1) {
    position = text.indexOf(" ", position + 1);
    back();
  }
  return 1;
}
