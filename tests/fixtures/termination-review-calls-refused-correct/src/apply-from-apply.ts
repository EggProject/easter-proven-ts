function* few(): Generator<number, void, unknown> { yield 1; yield 2; }
export function run(): number { const all: number[] = Reflect.apply(Array.from, Array, [few()]) as number[]; return all.length; }
