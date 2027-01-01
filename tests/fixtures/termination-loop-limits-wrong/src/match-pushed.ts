export function matchPushed(text: string): number {
  let count = 0;
  const found = text.match(/a/gu) ?? ["a"];
  for (const word of found) {
    found.push(word);
    count = 1;
  }
  return count;
}
export const probe = (): unknown => matchPushed("aba");
