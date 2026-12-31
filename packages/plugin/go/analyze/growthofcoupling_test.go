package analyze_test

import "github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"

// coupledPrograms have parts that all other parts can reach.
func coupledPrograms() []growingProgram {
	return []growingProgram{
		{
			name: "a list of callbacks that every service reads", steps: settings.GrowthStepsOfUsualPrograms,
			start: "interface Order { readonly name: string; readonly price: number }\n" +
				"class Store {\n  private readonly orders: Order[] = [];\n" +
				"  private readonly listeners: ((order: Order) => void)[] = [];\n" +
				"  public listen(listener: (order: Order) => void): void { this.listeners.push(listener); }\n" +
				"  public add(order: Order): void {\n    this.orders.push(order);\n" +
				"    for (const listener of this.listeners) { listener(order); }\n  }\n" +
				"  public all(): Order[] { return this.orders; }\n}\nexport const store = new Store();\n",
			step: "export class Service# {\n  private last: Order[] = [];\n  public start(): void {\n" +
				"    store.listen((order: Order): void => { this.changed(order); });\n" +
				"    store.add({ name: \"#\", price: # });\n  }\n" +
				"  public changed(order: Order): void { this.last = [{ ...order, price: 0 }]; }\n" +
				"  public report(): string { return JSON.stringify({ last: this.last, all: store.all() }); }\n}\n",
			end: "",
		},
		{
			name: "objects of many classes that every place can get", steps: settings.GrowthStepsOfUsualPrograms,
			start: "",
			step: "class Item# {\n  public name: string = \"a\";\n" +
				"  public text(): { name: string } { return { name: this.name }; }\n}\n" +
				"export function add#(store: unknown[]): void { store.push(new Item#()); }\n" +
				"export function save#(value: unknown): string { return String(value); }\n",
			end: "",
		},
		{
			name: "a chain of functions that hand on a sorted copy", steps: settings.GrowthStepsOfCostlyPrograms,
			start: "interface Order { readonly name: string; readonly price: number }\n" +
				"export function joined0(orders: readonly Order[]): number { return orders.length; }\n",
			step: "export function joined#(orders: readonly Order[]): number {\n" +
				"  const result: Record<string, number> = {};\n" +
				"  for (const order of orders) { result[order.name] = order.price; }\n" +
				"  const sorted = [...orders].sort((left: Order, right: Order): number => " +
				"right.price - left.price);\n" +
				"  return Object.values(result).length + joined#-(sorted);\n}\n",
			end: "",
		},
		{
			name: "a traversal that calls a chain of functions", steps: settings.GrowthStepsOfCheapestPrograms,
			start: "interface Way { readonly name: string }\n" +
				"function call0(values: number[], way: Way, count: number): number {\n" +
				"  return values.length + way.name.length + count;\n}\n",
			step: "function call#(values: number[], way: Way, count: number): number {\n" +
				"  return call#-(values, way, count);\n}\n",
			end: "export function sum(values: number[], way: Way): number {\n  let count = 0;\n" +
				"  for (const value of values) { count = call#(values, way, value); }\n  return count;\n}\n",
		},
		{
			name: "a circle of functions that walk a tree", steps: settings.GrowthStepsOfCostlyPrograms,
			start: "interface Part { readonly name: string; readonly parts: readonly Part[] }\n" +
				"export function count0(part: Part): number { return last(part); }\n",
			step: "export function count#(part: Part): number {\n  let sum = part.name.length;\n" +
				"  for (const inner of part.parts) { sum += count#-(inner); }\n  return sum;\n}\n",
			end: "function last(part: Part): number {\n  let sum = 0;\n" +
				"  for (const inner of part.parts) { sum += count#(inner); }\n  return sum;\n}\n",
		},
	}
}
