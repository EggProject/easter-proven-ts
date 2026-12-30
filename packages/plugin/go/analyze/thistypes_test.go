package analyze_test

import "testing"

const itemWithThis = `
export class Item { readonly price: PositiveNumber = 1; more(other: this): number { return other.price; } }
export class Taxed extends Item { readonly tax: PositiveNumber = 1; }
export class Shelf<Label> {
  constructor(readonly label: Label) {}
  more(other: this): number { return other === this ? 1 : 2; }
}
`

func TestWrongValuesOfTheTypeThis(test *testing.T) {
	test.Parallel()
	expectWrongPrograms(test, map[string]reportedProgram{
		"an argument": {want: isViolated(), source: itemWithThis + `
export function wrong(item: Item, more: Item["more"]): number { return item.more({ price: -1, more }); }
`},
		"an argument of the type typeof this": {want: isViolated(), source: `
export class Item { readonly price: PositiveNumber = 1; more(other: typeof this): number { return other.price; } }
export function wrong(item: Item, more: Item["more"]): number { return item.more({ price: -1, more }); }
`},
		"an argument of a function in a field": {want: isViolated(), source: `
export interface Item { readonly price: PositiveNumber; readonly more: (other: this) => number }
export function wrong(item: Item, more: Item["more"]): number { return item.more({ price: -1, more }); }
`},
		"a field of the class that extends": {want: isViolated(), source: itemWithThis + `
export function wrong(item: Taxed, more: Taxed["more"]): number { return item.more({ price: 1, tax: -1, more }); }
`},
		"a field of a generic class": {want: isViolated(), source: itemWithThis + `
export function wrong(shelf: Shelf<PositiveNumber>, more: Shelf<PositiveNumber>["more"]): number {
  return shelf.more({ label: -1, more });
}
`},
		"a list of the type this": {want: isViolated(), source: `
export class Item { readonly price: PositiveNumber = 1; more(all: readonly this[]): number { return all.length; } }
export class Taxed extends Item { readonly tax: PositiveNumber = 1; }
export function wrong(item: Taxed, more: Taxed["more"]): number { return item.more([{ price: 1, tax: -1, more }]); }
`},
		"a list of the type this of the same class": {want: isViolated(), source: `
export class Item { readonly price: PositiveNumber = 1; more(all: readonly this[]): number { return all.length; } }
export function wrong(item: Item, more: Item["more"]): number { return item.more([{ price: -1, more }]); }
`},
		"a method that is taken out of the object": {want: isViolated(), source: itemWithThis + `
export function wrong(more: Item["more"]): number { return more({ price: -1, more }); }
`},
	})
}

func TestWrongFieldsOfTheTypeThis(test *testing.T) {
	test.Parallel()
	expectWrongPrograms(test, map[string]reportedProgram{
		"a field that is written": {want: isViolated(), source: `
export interface Item { price: PositiveNumber; next?: this }
export function wrong(item: Item): void { item.next = { price: -1 }; }
`},
		"a field that is written in an object that extends": {want: isViolated(), source: `
export interface Item { next?: this }
export interface Taxed extends Item { tax: PositiveNumber }
export function wrong(item: Taxed): void { item.next = { tax: -1 }; }
`},
		"a field of a literal": {want: isViolated(), source: `
export interface Item { price: PositiveNumber; next?: this }
export function wrong(): Item { return { price: 1, next: { price: -1 } }; }
`},
		"a field of a literal that extends": {want: isViolated(), source: `
export interface Item { next?: this }
export interface Taxed extends Item { tax: PositiveNumber }
export function wrong(): Taxed { return { tax: 1, next: { tax: -1 } }; }
`},
		"a field of a result": {want: isViolated(), source: `
export interface Item { price: PositiveNumber; self(): this }
export function wrong(item: Item): void { item.self().price = -1; }
`},
		"a field of a type computed from this": {want: isViolated(), source: `
export interface Item { price: number; next?: Partial<this> }
export interface Priced extends Item { price: PositiveNumber }
export function wrong(): Priced { return { price: 1, next: { price: -1 } }; }
`},
		"a method that is inherited twice": {want: isViolated(), source: `
export interface Item<Label> { readonly label: Label; readonly more: (others: this[]) => number }
export interface Named<Name> extends Item<Name> { readonly name: string }
export interface Taxed extends Named<PositiveNumber> { readonly tax: number }
export function wrong(item: Taxed): number { return item.more([{ label: -1, name: "a", tax: 1, more: item.more }]); }
`},
		"a type assertion": {want: isUnfollowed(), source: `
export class Item { readonly price: PositiveNumber = 1; more(): this { return { price: -1 } as this; } }
`},
	})
}

func TestCorrectValuesOfTheTypeThis(test *testing.T) {
	test.Parallel()
	expectCorrectPrograms(test, map[string]string{
		"methods of classes that extend a collection": `
class Names extends Set<string> { override add(name: string): this { return this; } }
class Prices extends Map<string, number> { more(): this { return this; } }
class Items extends Array<number> { more(): this { return this; } }
function make(): Names { const made = new Names(); return made; }
function price(): Prices { const made = new Prices(); return made; }
function item(): Items { const made = new Items(); return made; }
export function correct(): number { make().add("a"); price().more(); item().more(); return 1; }
`,
		"an instance": itemWithThis + `
export function same(first: Item, second: Item): number { return first.more(second); }
export function shelf(first: Shelf<string>, second: Shelf<string>): number { return first.more(second); }
`,
		"typeof this": `
export class Item { id: number = 1; isSame(other: typeof this): boolean { return other.id === this.id; } }
export function same(): boolean { return new Item().isSame(new Item()); }
`,
		"a tree without a contract": `
export interface Tree { name: string; children: this[] }
export interface Named extends Tree { title: string }
export function leaf(): Named { return { name: "a", title: "b", children: [] }; }
`,
		"a field that is declared again": `
export interface Item { next?: this }
export interface Priced extends Item { price: PositiveNumber; next?: never }
export interface Taxed extends Priced { tax: PositiveNumber }
export function taxed(): Taxed { return { price: 1, tax: 1 }; }
`,
		"a chain of calls": `
export interface Query { readonly size: PositiveNumber; same(): this }
export function size(query: Query): PositiveNumber { return query.same().same().size; }
`,
		"a tree with a contract": `
export interface Tree { price: PositiveNumber; children: this[] }
export function leaf(): Tree { return { price: 1, children: [{ price: 2, children: [] }] }; }
`,
	})
}
