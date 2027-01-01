// A reference to an empty group.
export function f(text: string): string {
  const pattern = /(?:(?<name>a)|b)?\k<name>/gu;
  let last = "";
  for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) {
    last = found[0];
  }
  return last;
}
