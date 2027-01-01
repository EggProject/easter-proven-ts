const kind: typeof Symbol.species = Symbol.species;
class Other extends Array<number> { public constructor() { super(); run(); } }
class List extends Array<number> { public static override get [kind](): any { return Other; } }
export function run(): void { const list: List = new List(); list.map((value: number): number => value); }
