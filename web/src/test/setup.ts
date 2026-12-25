import '@testing-library/jest-dom/vitest';
import { cleanup } from '@testing-library/react';
import { afterEach } from 'vitest';
import { endSession } from '../api/session.ts';

afterEach(() => {
  cleanup();
  endSession();
  sessionStorage.clear();
});
