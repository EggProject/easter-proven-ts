export function run(): number { return (Reflect.apply([1].map, [1, 2], [(one: number): number => one + 1]) as number[]).length; }
export function has(value: object, name: string): boolean { return Reflect.apply(Object.prototype.hasOwnProperty, value, [name]) as boolean; }
