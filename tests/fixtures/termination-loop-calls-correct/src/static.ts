class Text {
  static clean(text: string): string {
    return text.trim();
  }
}
export function staticLoop(items: readonly string[]): string {
  let last = "";
  for (const item of items) {
    last = Text.clean(item);
  }
  return last;
}
export const probe = (): unknown => staticLoop([" a"]);
