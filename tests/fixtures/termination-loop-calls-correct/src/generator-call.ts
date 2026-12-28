function* parts(text: string): Generator<string, void> {
  yield text;
  yield text;
}
export function generatorCall(texts: readonly string[]): string[] {
  const lines: string[] = [];
  for (const text of texts) {
    for (const part of parts(text)) {
      lines.push(part);
    }
  }
  return lines;
}
export const probe = (): unknown => generatorCall(["a"]);
