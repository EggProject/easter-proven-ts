class Steps extends Array<number> { public get 0(): number { run(); return 1; } }
export function run(): void { const [first]: Steps = new Steps(1); void first; }
