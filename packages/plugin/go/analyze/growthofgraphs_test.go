package analyze_test

import "github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"

// graphPrograms have many walks that note what they have visited, many lists that grow while they are
// walked, and many recursions that change their way once.
func graphPrograms() []growingProgram {
	return []growingProgram{
		{
			name: "walks over a graph", steps: settings.GrowthStepsOfCostlyPrograms,
			start: "",
			step: "export function reach#(\n" +
				"  start: string, graph: ReadonlyMap<string, readonly string[]>): number {\n" +
				"  const seen = new Set<string>();\n  const queue: string[] = [start];\n" +
				"  for (const name of queue) {\n" +
				"    if (seen.has(name)) { continue; }\n    seen.add(name);\n" +
				"    queue.push(...(graph.get(name) ?? []));\n  }\n  return seen.size;\n}\n",
			end: "",
		},
		{
			name: "recursions over a graph", steps: settings.GrowthStepsOfCostlyPrograms,
			start: "",
			step: "export function visit#(\n" +
				"  name: string, graph: ReadonlyMap<string, readonly string[]>, seen: Set<string>): void {\n" +
				"  if (seen.has(name)) { return; }\n  seen.add(name);\n" +
				"  for (const next of graph.get(name) ?? []) { visit#(next, graph, seen); }\n}\n",
			end: "",
		},
		{
			name: "a walk over a graph with many names for one value", steps: settings.GrowthStepsOfCostlyPrograms,
			start: "export function reach(start: string, graph: ReadonlyMap<string, readonly string[]>): number {\n" +
				"  const seen = new Set<string>();\n  const open: string[] = [start];\n  while (open.length > 0) {\n" +
				"    const name0 = open.pop();\n    if (name0 === undefined) { continue; }\n",
			step: "    const name# = name#-;\n",
			end: "    if (seen.has(name#)) { continue; }\n    seen.add(name#);\n" +
				"    open.push(...(graph.get(name#) ?? []));\n  }\n  return seen.size;\n}\n",
		},
		{
			name: "lists that grow while a place goes on", steps: settings.GrowthStepsOfCostlyPrograms,
			start: "interface Tree { readonly parts: readonly Tree[] }\n",
			step: "export function level#(root: Tree): number {\n  const queue: Tree[] = [root];\n" +
				"  for (const tree of queue) { queue.push(...tree.parts); }\n  return queue.length;\n}\n",
			end: "",
		},
		{
			name: "recursions that change their way once", steps: settings.GrowthStepsOfCostlyPrograms,
			start: "",
			step: "export function read#(value: number, again: boolean): number {\n" +
				"  return again ? read#(value, false) : value;\n}\n",
			end: "",
		},
		{
			name: "a recursion behind many constants", steps: settings.GrowthStepsOfUsualPrograms,
			start: "export function read(value: number, again: boolean): number {\n  const again0 = false;\n",
			step:  "  const again# = again#-;\n",
			end:   "  return again ? read(value, again#) : value;\n}\n",
		},
	}
}
