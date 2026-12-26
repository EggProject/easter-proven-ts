// A property with a star.
export function f(text: string): string {
  const pattern = /\p{L}*/gu;
  let last = "";
  for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) {
    last = found[0];
  }
  return last;
}
