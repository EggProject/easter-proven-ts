// Two searches in a round.
export function f(text: string): string {
  const pattern = /[a-z]+/gu;
  let last = "";
  for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) {
    last = found[0];
    pattern.test(text);
  }
  return last;
}
