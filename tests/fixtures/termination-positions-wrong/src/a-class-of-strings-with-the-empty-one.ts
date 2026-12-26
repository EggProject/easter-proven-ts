// A class of strings with the empty one.
export function f(text: string): string {
  const pattern = /[\q{abc|}]/gv;
  let last = "";
  for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) {
    last = found[0];
  }
  return last;
}
