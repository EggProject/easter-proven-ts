export const inner = ([a, ...b]: readonly number[]): number => a + b.length;
export function later({ items: [a, ...b], price }: { readonly items: readonly number[]; readonly price: number }): number { return a + b.length * 10 + price; }
export function laterParameter({ items: [a, ...b] }: { readonly items: readonly number[]; readonly price: number }, { price }: { readonly price: number }): number { return a + b.length * 10 + price; }
export default { inner, laterParameter };
