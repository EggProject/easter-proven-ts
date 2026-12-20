import type { JSX, ReactNode } from "react";

export const metadata = { title: "ts-contracts Next.js cart" };

export default function RootLayout(properties: { children: ReactNode }): JSX.Element {
  return (
    <html lang="en">
      <body>{properties.children}</body>
    </html>
  );
}
