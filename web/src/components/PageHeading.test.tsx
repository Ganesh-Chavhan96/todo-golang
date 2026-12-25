import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Link, MemoryRouter, Route, Routes } from 'react-router';
import { describe, expect, it } from 'vitest';
import { PageHeading } from './PageHeading.tsx';

describe('page heading', () => {
  it('takes the focus on navigation, not on the first load', async () => {
    render(
      <MemoryRouter>
        <Routes>
          <Route
            path="/"
            element={
              <>
                <PageHeading>Home</PageHeading>
                <Link to="/next">Next</Link>
              </>
            }
          />
          <Route path="/next" element={<PageHeading>Next page</PageHeading>} />
        </Routes>
      </MemoryRouter>,
    );
    expect(screen.getByRole('heading', { name: 'Home' })).not.toHaveFocus();
    expect(document.title).toBe('Home · Todo-Golang');

    await userEvent.click(screen.getByRole('link', { name: 'Next' }));

    expect(screen.getByRole('heading', { name: 'Next page' })).toHaveFocus();
    expect(document.title).toBe('Next page · Todo-Golang');
  });
});
