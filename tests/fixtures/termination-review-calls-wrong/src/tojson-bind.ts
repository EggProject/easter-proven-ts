function make(): { child: unknown } { return { child: { toJSON: make.bind(undefined) } }; }
export function run(): string { return JSON.stringify({ toJSON: make.bind(undefined) }); }
