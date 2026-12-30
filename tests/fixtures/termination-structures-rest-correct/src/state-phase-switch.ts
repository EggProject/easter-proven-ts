type Phase = "start" | "middle" | "end";
export function p(phase: Phase): number { switch (phase) { case "start": return p("middle"); case "middle": return p("end"); default: return 1; } }
