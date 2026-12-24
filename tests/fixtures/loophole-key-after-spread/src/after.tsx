const title: { readonly title: string } = { title: "a" };

// TypeScript imports createElement from ./own for this element, and jsx from ./own/jsx-runtime for others.
export const after: string = <p {...title} key="b" />;
