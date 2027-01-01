export const waiting: string[] = ["a"];
let later: () => void = (): void => {};
function runForAssigned(use: () => void): number { let n = 0; for (const name of waiting) { use(); n += name.length; } return n; }
export function setLater(use: () => void): void { later = use; }
export function assigned(): number { return runForAssigned(later); }
