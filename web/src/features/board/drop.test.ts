import { describe, expect, it } from 'vitest';
import { columnDropId, computeDrop, type ColumnIds, type Drop } from './drop.ts';

const columns: ColumnIds = { pending: ['a', 'b', 'c'], in_progress: ['x', 'y'], done: [] };
const drop = (activeId: string, overId: string, below = false): Drop => ({
  activeId,
  overId,
  below,
});

describe('computeDrop within a column', () => {
  it('places a todo before another one when moved up', () => {
    expect(computeDrop(columns, drop('c', 'a'))).toMatchObject({
      order: ['c', 'a', 'b'],
      move: { status: 'pending', before_id: 'a' },
    });
  });

  it('places a todo before the one that follows when moved down', () => {
    expect(computeDrop(columns, drop('a', 'b'))).toMatchObject({
      order: ['b', 'a', 'c'],
      move: { status: 'pending', before_id: 'c' },
    });
  });

  it('uses after_id at the bottom', () => {
    const expected = { status: 'pending', after_id: 'c' };
    expect(computeDrop(columns, drop('a', 'c'))?.move).toEqual(expected);
    expect(computeDrop(columns, drop('a', columnDropId('pending')))?.move).toEqual(expected);
  });

  it('does nothing when the order stays the same', () => {
    expect(computeDrop(columns, drop('b', 'b'))).toBeNull();
    expect(computeDrop(columns, drop('c', columnDropId('pending')))).toBeNull();
  });
});

describe('computeDrop across columns', () => {
  it('places a todo above or below the card it was dropped on', () => {
    expect(computeDrop(columns, drop('a', 'y'))?.move).toEqual({
      status: 'in_progress',
      before_id: 'y',
    });
    expect(computeDrop(columns, drop('a', 'y', true))?.move).toEqual({
      status: 'in_progress',
      after_id: 'y',
    });
  });

  it('appends to the loaded todos when dropped on the column', () => {
    expect(computeDrop(columns, drop('a', columnDropId('in_progress')))).toMatchObject({
      from: 'pending',
      to: 'in_progress',
      order: ['x', 'y', 'a'],
      move: { status: 'in_progress', after_id: 'y' },
    });
  });

  it('sends only the status for an empty column', () => {
    expect(computeDrop(columns, drop('a', columnDropId('done')))?.move).toEqual({
      status: 'done',
    });
  });

  it('ignores unknown IDs', () => {
    expect(computeDrop(columns, drop('a', 'nope'))).toBeNull();
    expect(computeDrop(columns, drop('nope', 'a'))).toBeNull();
  });
});
