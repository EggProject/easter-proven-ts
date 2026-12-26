// A getter of an earlier call holds the group.
export function f(
  names: readonly string[],
  box: { readonly price: number },
): { list: string[] | undefined; readonly price: number } {
  const groups = new Map<string, string[]>();
  groups.set("a", ["a"]);
  const made = {
    list: groups.get("a"),
    get price(): number {
      groups.get("a")?.push("b");
      return 1;
    },
  };
  let last = 0;
  for (const name of names) {
    last = box.price;
  }
  return made;
}
