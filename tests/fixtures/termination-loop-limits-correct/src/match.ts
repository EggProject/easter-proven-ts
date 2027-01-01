export function match(text: string): number {
  let count = 0;
  for (const word of text.match(/a/gu) ?? []) {
    if (word === "a") {
      count = 1;
    }
  }
  return count;
}
export const probe = (): unknown => match("aba");
