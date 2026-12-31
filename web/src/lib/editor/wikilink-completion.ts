import type { LinkTarget, LinkTargetType } from '../vault-tree';

const TYPE_LABELS: Record<LinkTargetType, string> = {
	note: 'note',
	whiteboard: 'whiteboard',
	attachment: 'attachment'
};

export interface WikilinkCompletionOption {
	label: string;
	type: LinkTargetType;
	detail: string;
}

export interface WikilinkInsertion {
	from: number;
	to: number;
	insert: string;
	anchor: number;
}

export function wikilinkCompletionOption(target: LinkTarget): WikilinkCompletionOption {
	const label = target.type === 'note' ? target.path.replace(/\.md$/i, '') : target.path;
	const slash = target.path.lastIndexOf('/');
	const folder = slash >= 0 ? target.path.slice(0, slash) : '';
	const typeLabel = TYPE_LABELS[target.type];
	return {
		label,
		type: target.type,
		detail: folder ? `${typeLabel} · ${folder}` : typeLabel
	};
}

export function wikilinkCompletionOptions(targets: LinkTarget[]): WikilinkCompletionOption[] {
	const unique = [...new Map(targets.map((target) => [target.path, target])).values()];
	return unique.sort((a, b) => a.path.localeCompare(b.path)).map(wikilinkCompletionOption);
}

export function wikilinkInsertion(
	text: string,
	from: number,
	to: number,
	label: string
): WikilinkInsertion {
	const suffix = text.slice(to, to + 2).startsWith(']]') ? '' : ']]';
	return {
		from,
		to,
		insert: label + suffix,
		anchor: from + label.length
	};
}
