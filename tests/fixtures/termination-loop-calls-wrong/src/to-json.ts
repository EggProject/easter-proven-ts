type Item = { toJSON(): number };
export function toJson(items: Item[]): string {
  let text = "";
  for (const item of items) {
    text = JSON.stringify(item);
  }
  return text;
}
export const probe = (): string => {
  const items: Item[] = [];
  items.push({
    toJSON: (): number => {
      items.push(items[0]!);
      return 1;
    },
  });
  return toJson(items);
};
