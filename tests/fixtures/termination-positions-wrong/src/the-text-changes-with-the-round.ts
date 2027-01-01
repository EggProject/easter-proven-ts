// The text changes with the round.
export function f(texts: readonly string[]): string {
  const pattern = /a/gu;
  let last = "";
  let index = 0;
  for (let found = pattern.exec("a"); found !== null; found = pattern.exec(texts[index] ?? "a")) {
    last = found[0];
    index = 1 - index;
  }
  return last;
}
