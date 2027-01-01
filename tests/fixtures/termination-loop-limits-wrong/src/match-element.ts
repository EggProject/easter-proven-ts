export function matchElement(found: RegExpMatchArray): number {
  let count = 0;
  for (const word of found) {
    found[found.length] = word;
    count = 1;
  }
  return count;
}
export const probe = (): unknown => matchElement("aba".match(/a/u)!);
