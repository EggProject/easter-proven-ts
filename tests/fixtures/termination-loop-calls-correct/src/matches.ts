export function matches(texts: readonly string[]): string[] {
  const found: string[] = [];
  for (const text of texts) {
    for (const match of text.matchAll(/a/gu)) {
      found.push(match[0]);
    }
  }
  return found;
}
export const probe = (): unknown => matches(["aba"]);
