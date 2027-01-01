export function replaceCallbackName(items: string[]): number {
  const add = (text: string): string => {
    items.push(text);
    return text;
  };
  let n = 0;
  for (const item of items) {
    void item.replace(/a/gu, add).length;
  }
  return n;
}
export const probe = (): number => replaceCallbackName(["a"]);
