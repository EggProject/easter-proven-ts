function step(): number { Object.defineProperty({}, "size", { get value(): number { return step(); } }); return 1; }
export function run(): number { return step(); }
