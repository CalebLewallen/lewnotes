import { describe, expect, it } from 'vitest';

import {
	wikilinkCompletionOption,
	wikilinkCompletionOptions,
	wikilinkInsertion
} from './wikilink-completion';

describe('wikilink completion labels and details', () => {
	it('strips .md from notes and shows the type and folder', () => {
		expect(wikilinkCompletionOption({ path: 'inbox/Kitchen.md', type: 'note' })).toEqual({
			label: 'inbox/Kitchen',
			type: 'note',
			detail: 'note · inbox'
		});
		expect(wikilinkCompletionOption({ path: 'Notes/Readme.MD', type: 'note' })).toEqual({
			label: 'Notes/Readme',
			type: 'note',
			detail: 'note · Notes'
		});
	});

	it('keeps full whiteboard and attachment paths with their type labels', () => {
		expect(
			wikilinkCompletionOption({ path: 'inbox/Plan.excalidraw', type: 'whiteboard' })
		).toEqual({
			label: 'inbox/Plan.excalidraw',
			type: 'whiteboard',
			detail: 'whiteboard · inbox'
		});
		expect(
			wikilinkCompletionOption({ path: 'attachments/sketch.png', type: 'attachment' })
		).toEqual({
			label: 'attachments/sketch.png',
			type: 'attachment',
			detail: 'attachment · attachments'
		});
	});

	it('omits the folder separator for vault-root targets', () => {
		expect(wikilinkCompletionOption({ path: 'Root.md', type: 'note' })).toEqual({
			label: 'Root',
			type: 'note',
			detail: 'note'
		});
		expect(wikilinkCompletionOption({ path: 'diagram.png', type: 'attachment' })).toEqual({
			label: 'diagram.png',
			type: 'attachment',
			detail: 'attachment'
		});
	});

	it('dedupes targets by path and sorts by path', () => {
		expect(
			wikilinkCompletionOptions([
				{ path: 'inbox/Plan.excalidraw', type: 'whiteboard' },
				{ path: 'inbox/Kitchen.md', type: 'note' },
				{ path: 'inbox/Kitchen.md', type: 'note' },
				{ path: 'attachments/sketch.png', type: 'attachment' }
			])
		).toEqual([
			{
				label: 'attachments/sketch.png',
				type: 'attachment',
				detail: 'attachment · attachments'
			},
			{ label: 'inbox/Kitchen', type: 'note', detail: 'note · inbox' },
			{
				label: 'inbox/Plan.excalidraw',
				type: 'whiteboard',
				detail: 'whiteboard · inbox'
			}
		]);
	});
});

describe('wikilink insertion', () => {
	it('appends closing brackets when the target has none', () => {
		const doc = '[[ki';
		const insertion = wikilinkInsertion(doc, 2, 4, 'inbox/Kitchen');
		expect(insertion).toEqual({
			from: 2,
			to: 4,
			insert: 'inbox/Kitchen]]',
			anchor: 2 + 'inbox/Kitchen'.length
		});
		expect(doc.slice(0, insertion.from) + insertion.insert + doc.slice(insertion.to)).toBe(
			'[[inbox/Kitchen]]'
		);
	});

	it('reuses existing closing brackets for notes', () => {
		const doc = '[[ki]]';
		const insertion = wikilinkInsertion(doc, 2, 4, 'inbox/Kitchen');
		expect(insertion).toEqual({
			from: 2,
			to: 4,
			insert: 'inbox/Kitchen',
			anchor: 2 + 'inbox/Kitchen'.length
		});
		expect(doc.slice(0, insertion.from) + insertion.insert + doc.slice(insertion.to)).toBe(
			'[[inbox/Kitchen]]'
		);
	});

	it('maps embeds for attachments and whiteboards, leaving the caret before ]]', () => {
		const attachmentDoc = '![[sket';
		const attachment = wikilinkInsertion(
			attachmentDoc,
			3,
			7,
			'attachments/sketch.png'
		);
		expect(attachment).toEqual({
			from: 3,
			to: 7,
			insert: 'attachments/sketch.png]]',
			anchor: 3 + 'attachments/sketch.png'.length
		});
		expect(
			attachmentDoc.slice(0, attachment.from) +
				attachment.insert +
				attachmentDoc.slice(attachment.to)
		).toBe('![[attachments/sketch.png]]');

		const boardDoc = '![[Plan]]';
		const board = wikilinkInsertion(boardDoc, 3, 7, 'inbox/Plan.excalidraw');
		expect(board).toEqual({
			from: 3,
			to: 7,
			insert: 'inbox/Plan.excalidraw',
			anchor: 3 + 'inbox/Plan.excalidraw'.length
		});
		expect(boardDoc.slice(0, board.from) + board.insert + boardDoc.slice(board.to)).toBe(
			'![[inbox/Plan.excalidraw]]'
		);
	});
});
