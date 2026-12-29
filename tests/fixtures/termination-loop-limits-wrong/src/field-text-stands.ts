export function fieldTextStands(item: { readonly name: string }): number {
  let last = 0;
  for (let index = 0; index < item.name.length;) {
    last = item.name.charCodeAt(index);
  }
  return last;
}
export const probe = (): unknown => fieldTextStands({ name: "ab" });
