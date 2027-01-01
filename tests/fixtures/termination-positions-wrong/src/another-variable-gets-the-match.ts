// Another variable gets the match.
export function f(text: string): string {
  const pattern = /a/gu;
  let last = "";
  let found = pattern.exec(text);
  let other = found;
  while (found !== null) {
    last = found[0];
    other = pattern.exec(text);
  }
  return last;
}
