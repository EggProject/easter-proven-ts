export function matchAlias(found: RegExpMatchArray, all: string[]): number {
  let count = 0;
  for (const word of found) {
    all.push(word);
    count = 1;
  }
  return count;
}
export const probe = (): unknown =>
  (() => {
    const found = "aba".match(/a/u)!;
    return matchAlias(found, found);
  })();
