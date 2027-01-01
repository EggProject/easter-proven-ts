function change(_key: string, _value: unknown): unknown { return { child: 1 }; }
export function run(): string { return JSON.stringify(1, change.bind(undefined)); }
