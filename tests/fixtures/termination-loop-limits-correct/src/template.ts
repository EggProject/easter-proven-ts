export function template(texts: TemplateStringsArray): number {
  let count = 0;
  for (const text of texts) {
    if (text === "a") {
      count = 1;
    }
  }
  return count;
}
export const probe = (): unknown => template`a`;
