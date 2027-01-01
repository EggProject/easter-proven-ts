// A method of the library that is bound to one object and called on another one.
export function boundPicked(list: number[], all: Set<number>): void { const tools: Pick<Set<number>, "add"> = { add: all.add.bind(all) }; for (const value of all) { tools.add(value + 1); } }
export const probe = (): void => boundPicked([1], new Set([1]));
