export function run(): number { return (Reflect.apply([1].map, [1], [(): number => run()]) as number[]).length; }
