export function f(values: readonly { readonly n: number }[], visit: (value: { readonly n: number }) => void): void { for (const value of values) { visit(value); } }
