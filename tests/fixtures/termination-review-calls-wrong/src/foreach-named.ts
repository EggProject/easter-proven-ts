export function run(list: number[]): void { list.forEach(function visit(value: number): void { visit(value); }); }
