export function read(item: { readonly price: number }): number { const value: unknown = Reflect.get(item, "price"); return !(typeof value === "number") ? 0 : value + 1; }
// RUN: return m.read({ price: 1 })
