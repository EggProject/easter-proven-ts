type Tag = (parts: TemplateStringsArray) => string;
interface Theme { tags: { css: Tag } }
export function none(theme: Theme): string { return theme.tags.css`x`; }
export default {  };
