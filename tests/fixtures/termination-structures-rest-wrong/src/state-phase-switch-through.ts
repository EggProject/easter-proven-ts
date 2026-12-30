type Phase = "start" | "middle" | "end";
export function p(phase: Phase): number { let sum = 0; switch (phase) { case "start": sum += 1; case "middle": return p("start"); default: return sum; } }
