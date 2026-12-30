export function run(list: string[]): void { const copy: string[] = structuredClone(list); for (const one of list) { copy.push(one); } }
