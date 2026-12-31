// Inserts an uploaded attachment's markdown on its own line at the caret (or
// drop position) and returns the updated text plus the caret after the embed.

export interface InsertResult {
	value: string;
	pos: number;
}

export function insertMarkdownAt(value: string, pos: number, markdown: string): InsertResult {
	const at = Math.min(Math.max(pos, 0), value.length);
	const before = value.slice(0, at);
	const after = value.slice(at);
	const prefix = before && !before.endsWith('\n') ? '\n' : '';
	const suffix = after && !after.startsWith('\n') ? '\n' : '';
	const inserted = `${prefix}${markdown}${suffix}`;
	return {
		value: before + inserted + after,
		pos: at + prefix.length + markdown.length
	};
}
