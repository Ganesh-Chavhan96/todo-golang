import { render } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, Route, Routes } from 'react-router';

/** Renders a screen at a URL that matches its route pattern. */
export function renderAt(url: string, pattern: string, screen: ReactNode) {
  return render(
    <MemoryRouter initialEntries={[url]}>
      <Routes>
        <Route path={pattern} element={screen} />
        <Route path="*" element={<p>Another screen</p>} />
      </Routes>
    </MemoryRouter>,
  );
}
