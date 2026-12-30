export function fSkipSpacesThenAlwaysOneCorrect(text: string): number { let at = 0; while (at < text.length) { while (at < text.length && text[at] === " ") { at++; } at++; } return at; }

export function fSkipSpacesThenOneCorrect(text: string): number { let at = 0; while (at < text.length) { while (at < text.length && text[at] === " ") { at++; } if (at < text.length) { at++; } } return at; }
