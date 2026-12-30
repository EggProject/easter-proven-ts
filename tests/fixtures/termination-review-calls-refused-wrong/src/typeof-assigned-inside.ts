const other: unknown = 1;
function isNumber(given: unknown): given is number { return given !== null || given === undefined; }
export function show(): number { const value: unknown = { valueOf: show }; void [other, isNumber]; return ((): number => { let mine: unknown = 1; if (typeof mine === "number") { mine = value; return (mine as number) + 1; } return 0; })(); }
