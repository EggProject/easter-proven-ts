// A round without a search.
export function f(text: string): string {
  const pattern = /[a-z]+/gu;
  let last = "";
  let found = pattern.exec(text);
  while (found !== null) {
    last = found[0];
    if (last === "a") {
      continue;
    }
    found = pattern.exec(text);
  }
  return last;
}
