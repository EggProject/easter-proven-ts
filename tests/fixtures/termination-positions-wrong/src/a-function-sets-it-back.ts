// A function sets it back.
export function f(text: string): string {
  const pattern = /[a-z]+/gu;
  const back = (): void => {
    pattern.lastIndex = 0;
  };
  let last = "";
  for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) {
    last = found[0];
    back();
  }
  return last;
}
