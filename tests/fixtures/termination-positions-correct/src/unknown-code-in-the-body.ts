// Unknown code in the body.
export function f(text: string, run: (word: string) => void): void {
  const pattern = /[a-z]+/giu;
  let found = pattern.exec(text);
  while (found) {
    run(found[0]);
    found = pattern.exec(text);
  }
}
