export function matchInside(texts: readonly string[]): string[] {
  const count: string[] = [];
  for (const text of texts) {
    for (const word of text.match(/a/gu) ?? []) {
      if (word === "a") {
        count.push("b");
      }
    }
  }
  return count;
}
export const probe = (): unknown => matchInside(["aba"]);
