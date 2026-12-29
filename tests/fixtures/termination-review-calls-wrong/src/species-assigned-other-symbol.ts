class Other { public constructor() { run(); } }
const list: number[] = [1];
class Kind {}
(Kind as any)[Symbol.species] = Other;
(list as any).constructor = Kind;
export function run(): void { list.map((value: number): number => value); }
