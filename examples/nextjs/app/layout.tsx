import type { JSX, ReactNode } from "react";

const metadata = { title: "ts-contracts Next.js cart" };

/**
 * The root layout of the application.
 * @param {object} properties - The properties of the layout.
 * @param {ReactNode} properties.children - The page.
 * @returns {JSX.Element} The document.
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
