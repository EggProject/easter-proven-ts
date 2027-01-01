// An empty alternative.
export function f(text: string): string {
  const pattern = /a|b?/gu;
  let last = "";
  for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) {
    last = found[0];
  }
  return last;
}
