// A method of the library that is bound to one object and called on another one.
interface Adder extends Pick<Set<number>, "add"> { }
export function boundInterface(list: number[], all: Set<number>): void { const tools: Adder = all; for (const value of all) { tools.add(value + 1); } }
export const probe = (): void => boundInterface([1], new Set([1]));
