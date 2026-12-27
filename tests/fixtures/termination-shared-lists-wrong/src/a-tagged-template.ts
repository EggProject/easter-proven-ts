// The function of a template gets one object twice.
function put(
  text: TemplateStringsArray,
  first: { readonly items: string[] },
  second: { readonly items: string[] },
): void {
  for (const entry of first.items) {
    second.items.push(entry);
  }
}
export function run(): void {
  const box = { items: ["a"] };
  put`${box}${box}`;
}
