type Phase = "start" | "middle" | "end";
export function p(phase: Phase): number { if (phase === "start") { return p("middle"); } if (phase === "middle") { return p("start"); } return 1; }
