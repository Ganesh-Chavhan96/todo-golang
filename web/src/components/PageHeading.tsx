import { useEffect, useRef } from 'react';
import { useLocation } from 'react-router';

/**
 * The main heading of a screen. It names the document, and takes the focus when
 * the user navigated here, but not on the first load.
 */
export function PageHeading({ children }: { children: string }) {
  const heading = useRef<HTMLHeadingElement>(null);
  const { key } = useLocation();

  useEffect(() => {
    document.title = `${children} · Todo-Golang`;
  }, [children]);

  // "default" is the key of the first load.
  useEffect(() => {
    if (key !== 'default') heading.current?.focus();
  }, [key]);

  return (
    <h1 ref={heading} tabIndex={-1}>
      {children}
    </h1>
  );
}
