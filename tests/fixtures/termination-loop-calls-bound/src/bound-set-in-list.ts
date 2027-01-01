// A method of the library that is bound to one object and called on another one.
export function boundInList(list: number[], all: Set<number>): void { const tools = [all.add.bind(all)] as const; for (const value of all) { tools[0](value + 1); } }
export const probe = (): void => boundInList([1], new Set([1]));
