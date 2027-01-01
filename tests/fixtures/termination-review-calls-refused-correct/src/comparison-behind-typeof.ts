export function read(item: { readonly price: number }): number {
  const value: unknown = Reflect.get(item, "price");
  return typeof value === "number" && Number.isFinite(value) && value >= 0 ? value : 0;
}
