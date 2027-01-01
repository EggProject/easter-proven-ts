import type { PositiveInteger } from "@easter-proven-ts/types";

interface GoalADirectCorrect { readonly steps: PositiveInteger }
export function plainADirectCorrect(goal: GoalADirectCorrect): number { let index: number = 0; while (index < goal.steps) { index += 1; } return index; }
