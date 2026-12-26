// A unicode escape with a star.
export function f(text: string): string {
  const pattern = /\u{61}*/gu;
  let last = "";
  for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) {
    last = found[0];
  }
  return last;
}
