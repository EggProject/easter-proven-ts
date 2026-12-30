function step(): number { const given = { get detail(): number { void step(); return 1; } }; void new CustomEvent("a", given); return 1; }
export function run(): number { return step(); }
