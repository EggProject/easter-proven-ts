export class Basket { readonly items = new Set<number>([1]); public addFrom(other: Basket): number { for (const value of other.items) { this.items.add(value); } return this.items.size; } }
