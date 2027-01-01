export function run(): number { const object = new URLSearchParams("a=1");  let count: number = 0; for (const one of object) { void one; object.append("a", "1"); count++; } return count; }
