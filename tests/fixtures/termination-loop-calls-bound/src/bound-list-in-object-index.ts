// A method of the library that is bound to one object and called on another one.
export function boundInObject(list: number[], all: Set<number>): void { const tools = { push: list.push.bind(list) }; for (let index = 0; index < list.length; index++) { tools.push(index); } }
export const probe = (): void => boundInObject([1], new Set([1]));
