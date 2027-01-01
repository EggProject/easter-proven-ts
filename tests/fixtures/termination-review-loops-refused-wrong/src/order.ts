export function fSkipSpacesThenBackWrong(text: string): number { let at = 0; while (at < text.length) { while (at < text.length && text[at] === " ") { at++; } if (at > 0) { at--; } else { at++; } } return at; }

export function fSkipSpacesThenNoneWrong(text: string): number { let at = 0; while (at < text.length) { while (at < text.length && text[at] === " ") { at++; } if (at < text.length) { at += 0; } } return at; }

export function fSkipSpacesThenOneTooSmallWrong(most: number): number { let at = 9007199254740990; while (at < most) { while (at < most && at % 2 === 1) { at++; } at++; } return at; }
