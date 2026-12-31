package analyze_test

import "github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"

// coupledPrograms have parts that all other parts can reach.
func coupledPrograms() []growingProgram {
	return []growingProgram{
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
			name: "a traversal that calls a chain of functions", steps: settings.GrowthStepsOfCheapestPrograms,
			start: "interface Way { readonly name: string }\n" +
				"function call0(values: number[], way: Way, count: number): number {\n" +
				"  return values.length + way.name.length + count;\n}\n",
			step: "function call#(values: number[], way: Way, count: number): number {\n" +
				"  return call#-(values, way, count);\n}\n",
			end: "export function sum(values: number[], way: Way): number {\n  let count = 0;\n" +
				"  for (const value of values) { count = call#(values, way, value); }\n  return count;\n}\n",
		},
	}
}
