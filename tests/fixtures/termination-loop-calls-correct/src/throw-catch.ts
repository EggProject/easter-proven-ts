export function throwCatch(texts: readonly string[]): string[] {
  const lines: string[] = [];
  for (const text of texts) {
    try {
      if (text === "") {
        throw new Error("no name");
      }
    } catch (error) {
      lines.push(error instanceof Error ? error.message : "");
    }
  }
  return lines;
}
export const probe = (): unknown => throwCatch([""]);
