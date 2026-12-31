import { describe, expect, it } from 'vitest';

import { archivePathFor, isArchivedPath } from './paths';

describe('archive path helpers', () => {
	it('preserves the relative folder path under archive', () => {
		expect(archivePathFor('inbox/Kitchen.md')).toBe('archive/inbox/Kitchen.md');
		expect(archivePathFor('/projects')).toBe('archive/projects');
	});

	it('recognizes paths already inside archive', () => {
		expect(isArchivedPath('archive')).toBe(true);
		expect(isArchivedPath('archive/inbox/Kitchen.md')).toBe(true);
		expect(isArchivedPath('inbox/archive/Kitchen.md')).toBe(false);
		expect(archivePathFor('archive/Kitchen.md')).toBe('archive/Kitchen.md');
	});
});
