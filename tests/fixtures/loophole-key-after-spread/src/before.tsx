const title: { readonly title: string } = { title: "a" };
const keyed: { readonly key: string; readonly title: string } = { key: "a", title: "a" };
const { key, ...unkeyed } = keyed;

export const before: string = <p key="b" {...title} />;
export const taken: string = <p key={key} {...unkeyed} />;
export const literal: string = <p {...{ title: "a" }} key="b" />;
