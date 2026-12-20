import type { JSX, ReactNode } from "react";

const metadata = { title: "easter-proven-ts Next.js cart" };

/**
 * The root layout of the application.
 * @param properties - The properties of the layout.
 * @param properties.children - The page.
 * @returns The document.
 */
const RootLayout = (properties: Readonly<{ children: ReactNode }>): JSX.Element => {
  const { children } = properties;
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
};

export { metadata };
export default RootLayout;
