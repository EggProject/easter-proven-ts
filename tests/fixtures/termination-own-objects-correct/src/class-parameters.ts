export class Basket { readonly items: number[] = [1]; } export function f(to: Basket, from: Basket): number { for (const value of from.items) { to.items.push(value); } return to.items.length; }
