export class Basket { readonly items: number[] = [1]; public addFrom(other: Basket): number { for (const value of other.items) { this.items.push(value); } return this.items.length; } }
