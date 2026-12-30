export function read(item: { readonly price: number }): number { const value: unknown = Reflect.get(item, "price"); return ((): number => { if (typeof value !== "number") { return 0; } return value + 1; })(); }
// RUN: return m.read({ price: 1 })
