interface Good { price: number }
export function f(xs: readonly Good[]): Record<string, Good[]> { const r: Record<string, Good[]> = {};
  for (const x of xs) { const k: string = String(x.price); const all: Good[] = r[k] ?? []; all.push(x); r[k] = all; } return r; }
