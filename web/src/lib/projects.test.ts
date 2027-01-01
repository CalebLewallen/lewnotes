import { describe, expect, it } from 'vitest';

import { normalizeProjectKey, projectHubBody, projectKeyFromTitle } from './projects';

describe('project hub helpers', () => {
	it('derives and normalizes project keys', () => {
		expect(projectKeyFromTitle('Kitchen Renovation')).toBe('kitchen-renovation');
		expect(projectKeyFromTitle('  Trip — 2027!  ')).toBe('trip-2027');
		expect(projectKeyFromTitle('!!!')).toBe('project');
		expect(normalizeProjectKey(' +Kitchen ')).toBe('kitchen');
	});

	it('builds a starter hub body around the project key', () => {
		const body = projectHubBody('Kitchen Renovation', 'Kitchen', 'Replace the sink.');
		expect(body).toContain('# Kitchen Renovation');
		expect(body).toContain('Project key: `+kitchen`');
		expect(body).toContain('## Brief\n\nReplace the sink.');
		expect(body).toContain('## Decisions');
		expect(body).toContain('## References');
		expect(body).toContain('`+kitchen` tasks');
	});
});
