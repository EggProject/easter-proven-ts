const target: { go: number } = { go: 1 };
Reflect.apply(Object.defineProperty, Object, [target, "go", { get: (): number => run() }]);
export function run(): number { return target.go; }
