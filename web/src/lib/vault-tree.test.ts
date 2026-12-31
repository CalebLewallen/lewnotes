import { describe, expect, it } from 'vitest';

import type { TreeNode } from './api';
import { boardPaths, linkTargets, resolveBoardPath } from './vault-tree';

const tree: TreeNode[] = [
	{
		name: 'whiteboards',
		path: 'whiteboards',
		type: 'dir',
		children: [
			{ name: 'Kitchen.excalidraw', path: 'whiteboards/Kitchen.excalidraw', type: 'board' },
			{ name: 'Plan.excalidraw', path: 'whiteboards/Plan.excalidraw', type: 'board' }
		]
	},
	{
		name: 'other',
		path: 'other',
		type: 'dir',
		children: [
			{ name: 'Kitchen.excalidraw', path: 'other/Kitchen.excalidraw', type: 'board' }
		]
	},
	{ name: 'Root.excalidraw', path: 'Root.excalidraw', type: 'board' }
];

describe('wikilink completion targets', () => {
	it('collects typed notes, whiteboards, and attachments recursively', () => {
		expect(
			linkTargets([
				{
					name: 'inbox',
					path: 'inbox',
					type: 'dir',
					children: [
						{ name: 'Kitchen.md', path: 'inbox/Kitchen.md', type: 'note' },
						{ name: 'Plan.excalidraw', path: 'inbox/Plan.excalidraw', type: 'board' }
					]
				},
				{
					name: 'attachments',
					path: 'attachments',
					type: 'dir',
					children: [
						{ name: 'sketch.png', path: 'attachments/sketch.png', type: 'image' },
						{ name: 'spec.pdf', path: 'attachments/spec.pdf', type: 'image' },
						{ name: 'readme.txt', path: 'attachments/readme.txt', type: 'file' }
					]
				}
			])
		).toEqual([
			{ path: 'inbox/Kitchen.md', type: 'note' },
			{ path: 'inbox/Plan.excalidraw', type: 'whiteboard' },
			{ path: 'attachments/sketch.png', type: 'attachment' },
			{ path: 'attachments/spec.pdf', type: 'attachment' },
			{ path: 'attachments/readme.txt', type: 'attachment' }
		]);
	});
});

describe('whiteboard path resolution', () => {
	it('collects board paths recursively', () => {
		expect(boardPaths(tree)).toEqual([
			'whiteboards/Kitchen.excalidraw',
			'whiteboards/Plan.excalidraw',
			'other/Kitchen.excalidraw',
			'Root.excalidraw'
		]);
	});

	it('prefers an exact path over a duplicate basename', () => {
		expect(resolveBoardPath(tree, 'whiteboards/Kitchen.excalidraw')).toBe(
			'whiteboards/Kitchen.excalidraw'
		);
		expect(resolveBoardPath(tree, 'whiteboards/Plan')).toBe('whiteboards/Plan.excalidraw');
	});

	it('resolves a unique suffix or unique basename', () => {
		expect(resolveBoardPath(tree, 'other/Kitchen.excalidraw')).toBe(
			'other/Kitchen.excalidraw'
		);
		expect(resolveBoardPath(tree, 'Plan')).toBe('whiteboards/Plan.excalidraw');
		expect(resolveBoardPath(tree, 'Root')).toBe('Root.excalidraw');
	});

	it('returns null for ambiguous or missing targets', () => {
		expect(resolveBoardPath(tree, 'Kitchen')).toBeNull();
		expect(resolveBoardPath(tree, 'whiteboards/Missing.excalidraw')).toBeNull();
		expect(resolveBoardPath(tree, '')).toBeNull();
	});
});
