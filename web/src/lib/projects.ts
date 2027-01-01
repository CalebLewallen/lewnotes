export function normalizeProjectKey(raw: string): string {
	return raw.trim().replace(/^\+/, '').toLowerCase();
}

export function projectKeyFromTitle(title: string): string {
	const key = title
		.trim()
		.toLowerCase()
		.replace(/[^\p{L}\p{N}]+/gu, '-')
		.replace(/^-+|-+$/g, '');
	return key || 'project';
}

export function projectHubBody(title: string, key: string, brief = ''): string {
	const cleanTitle = title.trim() || 'Project';
	const cleanKey = normalizeProjectKey(key) || projectKeyFromTitle(cleanTitle);
	const briefText = brief.trim() || 'What this project is, why it matters, and what done looks like.';
	return `# ${cleanTitle}

Project key: \`+${cleanKey}\`

## Brief

${briefText}

## Decisions

- 

## References

- 

## Tasks

Add \`+${cleanKey}\` tasks in a todo file and link their long-form notes with \`note:<ref>\`.
`;
}
