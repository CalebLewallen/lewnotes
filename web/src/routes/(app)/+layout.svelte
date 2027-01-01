<script lang="ts">
	import { afterNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import BriefcaseIcon from '@lucide/svelte/icons/briefcase';
	import ChevronDownIcon from '@lucide/svelte/icons/chevron-down';
	import ChevronRightIcon from '@lucide/svelte/icons/chevron-right';
	import FileTextIcon from '@lucide/svelte/icons/file-text';
	import FolderIcon from '@lucide/svelte/icons/folder';
	import FolderOpenIcon from '@lucide/svelte/icons/folder-open';
	import ListTodoIcon from '@lucide/svelte/icons/list-todo';
	import LogOutIcon from '@lucide/svelte/icons/log-out';
	import MoreHorizontalIcon from '@lucide/svelte/icons/more-horizontal';
	import PresentationIcon from '@lucide/svelte/icons/presentation';
	import SettingsIcon from '@lucide/svelte/icons/settings';
	import TrashIcon from '@lucide/svelte/icons/trash';
	import XIcon from '@lucide/svelte/icons/x';
	import { onMount, tick, untrack } from 'svelte';

	import { api, ApiError, fileHref, noteHref, whiteboardHref, type TreeNode } from '#lib/api';
	import SearchPalette from '#lib/components/SearchPalette.svelte';
	import SettingsDialog from '#lib/components/settings/SettingsDialog.svelte';
	import SidebarAutoClose from '#lib/components/SidebarAutoClose.svelte';
	import { frontmatterForTitle } from '#lib/frontmatter';
	import { connectLive, disconnectLive, live } from '#lib/live.svelte.js';
	import {
		archivePathFor,
		folderPathForName,
		isArchivedPath,
		isAttachmentsPath,
		notePathForName,
		notePathInDir,
		parentDir,
		whiteboardPathForName,
		whiteboardPathInDir
	} from '#lib/paths';
	import { toast } from '#lib/toast';
	import { provideVaultTree } from '#lib/vault-tree';
	import { Button, buttonVariants } from '$lib/components/ui/button/index.js';
	import * as Dialog from '$lib/components/ui/dialog/index.js';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu/index.js';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Kbd } from '$lib/components/ui/kbd/index.js';
	import * as Sidebar from '$lib/components/ui/sidebar/index.js';
	import { Toaster } from '$lib/components/ui/sonner/index.js';
	import type { LayoutData } from './$types';

	let { data, children }: { data: LayoutData; children: import('svelte').Snippet } = $props();

	let loggingOut = $state(false);
	let searchOpen = $state(false);
	let settingsOpen = $state(false);
	let isMac = $state(false);
	let tree = $state<TreeNode[]>(untrack(() => data.tree));
	provideVaultTree(() => tree);
	let treeSequence = 0;
	let treeNonceSeen = 0;

	let creating = $state<{
		parent: string;
		type: 'note' | 'folder' | 'whiteboard';
		depth: number;
	} | null>(null);
	let createName = $state('');
	let createError = $state('');
	let createBusy = $state(false);
	let renaming = $state<{
		path: string;
		type: 'note' | 'dir' | 'board';
		id?: string;
		name: string;
		depth: number;
	} | null>(null);
	let renameName = $state('');
	let renameError = $state('');
	let renameBusy = $state(false);
	let deleteOpen = $state(false);
	let deleteTarget = $state<TreeNode | null>(null);
	let deleteError = $state('');
	let deleteBusy = $state(false);
	let archivingPath = $state<string | null>(null);
	let expanded = $state<Set<string>>(new Set());
	let dragNode = $state<TreeNode | null>(null);
	let dropTarget = $state<string | null>(null);

	interface FlatNode {
		node: TreeNode;
		depth: number;
	}

	function flatten(nodes: TreeNode[], depth = 0, out: FlatNode[] = []): FlatNode[] {
		for (const node of nodes) {
			out.push({ node, depth });
			if (node.type === 'dir' && node.children?.length && expanded.has(node.path)) {
				flatten(node.children, depth + 1, out);
			}
		}
		return out;
	}

	function collectDirPaths(nodes: TreeNode[], out: string[] = []): string[] {
		for (const node of nodes) {
			if (node.type === 'dir') {
				out.push(node.path);
				if (node.children?.length) collectDirPaths(node.children, out);
			}
		}
		return out;
	}

	const items = $derived(flatten(tree));
	const dirPaths = $derived(collectDirPaths(tree));
	const allCollapsed = $derived(dirPaths.length > 0 && dirPaths.every((path) => !expanded.has(path)));
	const currentPath = $derived(page.params.path ?? '');
	const noteRoute = $derived(page.url.pathname.startsWith('/n/'));
	const boardRoute = $derived(page.url.pathname.startsWith('/w/'));
	const deleteKind = $derived(
		deleteTarget?.type === 'dir'
			? 'folder'
			: deleteTarget?.type === 'board'
				? 'whiteboard'
				: deleteTarget?.type === 'image' || deleteTarget?.type === 'file'
					? 'attachment'
					: 'note'
	);

	afterNavigate(() => {
		creating = null;
		renaming = null;
	});

	$effect(() => {
		connectLive();
		return () => disconnectLive();
	});

	$effect(() => {
		const nonce = live.treeNonce;
		if (!nonce || nonce === treeNonceSeen) return;
		treeNonceSeen = nonce;
		void refreshTree();
	});

	onMount(() => {
		const mac = /Mac|iPhone|iPad|iPod/.test(`${navigator.platform} ${navigator.userAgent}`);
		isMac = mac;
		const onKey = (event: KeyboardEvent) => {
			const overlayOpen = document.querySelector(
				'dialog[open], [data-slot="sheet-content"], [data-slot="dropdown-menu-content"]'
			);
			if (!searchOpen && overlayOpen) return;
			const paletteShortcut = mac
				? event.metaKey && !event.ctrlKey && !event.altKey
				: event.altKey && !event.ctrlKey && !event.metaKey;
			if (paletteShortcut && event.key.toLowerCase() === 'k') {
				event.preventDefault();
				searchOpen = !searchOpen;
				return;
			}
			if (event.key === '/' && !searchOpen && !isEditable(event.target)) {
				event.preventDefault();
				searchOpen = true;
				return;
			}
			if (event.key === 'Escape') {
				if (creating) cancelCreate();
				else if (renaming) cancelRename();
			}
		};
		window.addEventListener('keydown', onKey);
		return () => window.removeEventListener('keydown', onKey);
	});

	async function refreshTree() {
		const sequence = ++treeSequence;
		try {
			const result = await api.tree(fetch);
			if (sequence === treeSequence) tree = result.tree;
		} catch (error) {
			if (error instanceof ApiError && error.status === 401) await goto('/login');
		}
	}

	async function logout() {
		loggingOut = true;
		try {
			await api.logout(fetch);
		} finally {
			await goto('/login');
		}
	}

	function nodeLabel(node: TreeNode): string {
		if (node.type === 'note') return node.name.replace(/\.md$/i, '');
		if (node.type === 'board') return node.name.replace(/\.excalidraw$/i, '');
		return node.name;
	}

	function isEditable(target: EventTarget | null): boolean {
		if (!(target instanceof HTMLElement)) return false;
		return (
			target.tagName === 'INPUT' ||
			target.tagName === 'TEXTAREA' ||
			target.tagName === 'SELECT' ||
			target.isContentEditable
		);
	}

	function startCreate(parent: string, type: 'note' | 'folder' | 'whiteboard', depth: number) {
		creating = { parent, type, depth };
		createName = '';
		createError = '';
		void tick().then(() => {
			document.querySelector<HTMLInputElement>('[data-inline-input]')?.focus();
		});
	}

	function cancelCreate() {
		creating = null;
		createName = '';
		createError = '';
	}

	async function submitCreate(event: SubmitEvent) {
		event.preventDefault();
		if (!creating || createBusy) return;
		const name = createName.trim();
		if (!name) {
			createError = 'Enter a name.';
			return;
		}
		const parent = creating.parent;
		createBusy = true;
		createError = '';
		try {
			if (creating.type === 'folder') {
				const path = folderPathForName(name, parent);
				await api.createDir(fetch, path);
				creating = null;
				createName = '';
				expandFolder(parent);
				toast(`Created folder ${path}.`);
				await refreshTree();
				return;
			}
			if (creating.type === 'whiteboard') {
				const path = whiteboardPathInDir(name, parent);
				const created = await api.createWhiteboard(fetch, path);
				creating = null;
				createName = '';
				expandFolder(parent);
				await refreshTree();
				await goto(whiteboardHref(created.path));
				return;
			}
			const path = notePathInDir(name, parent);
			const created = await api.createNote(fetch, { path, content: frontmatterForTitle(name) });
			creating = null;
			createName = '';
			expandFolder(parent);
			await refreshTree();
			await goto(noteHref(created.path));
		} catch (error) {
			createError = error instanceof ApiError ? error.message : 'Could not create it.';
		} finally {
			createBusy = false;
		}
	}

	function startRename(node: TreeNode, depth: number) {
		if (node.type !== 'note' && node.type !== 'dir' && node.type !== 'board') return;
		const type = node.type === 'dir' ? 'dir' : node.type === 'board' ? 'board' : 'note';
		const name =
			node.type === 'dir'
				? node.name
				: node.name.replace(node.type === 'board' ? /\.excalidraw$/i : /\.md$/i, '');
		renaming = {
			path: node.path,
			type,
			id: node.id,
			name,
			depth
		};
		renameName = renaming.name;
		renameError = '';
		void tick().then(() => {
			document.querySelector<HTMLInputElement>('[data-inline-input]')?.focus();
		});
	}

	function cancelRename() {
		renaming = null;
		renameName = '';
		renameError = '';
	}

	function toggleFolder(path: string) {
		const next = new Set(expanded);
		if (next.has(path)) next.delete(path);
		else next.add(path);
		expanded = next;
	}

	function expandFolder(path: string) {
		if (!path || expanded.has(path)) return;
		const next = new Set(expanded);
		next.add(path);
		expanded = next;
	}

	function toggleAllFolders() {
		expanded = allCollapsed ? new Set(dirPaths) : new Set<string>();
	}

	function canDropInto(node: TreeNode, targetDir: string): boolean {
		if (node.type !== 'dir' && node.type !== 'note') return false;
		if (node.path === targetDir || parentDir(node.path) === targetDir) return false;
		if (node.type === 'dir' && targetDir.startsWith(node.path + '/')) return false;
		if (isAttachmentsPath(targetDir) && !isAttachmentsPath(node.path)) return false;
		return true;
	}

	function startDrag(event: DragEvent, node: TreeNode) {
		dragNode = node;
		dropTarget = null;
		if (event.dataTransfer) {
			event.dataTransfer.effectAllowed = 'move';
			event.dataTransfer.setData('text/plain', node.path);
		}
	}

	function endDrag() {
		dragNode = null;
		dropTarget = null;
	}

	function dragOver(event: DragEvent, targetDir: string) {
		if (!dragNode || !canDropInto(dragNode, targetDir)) {
			if (dropTarget === targetDir) dropTarget = null;
			return;
		}
		event.preventDefault();
		if (event.dataTransfer) event.dataTransfer.dropEffect = 'move';
		if (dropTarget !== targetDir) dropTarget = targetDir;
	}

	function dragLeave(event: DragEvent, targetDir: string) {
		const current = event.currentTarget as HTMLElement | null;
		const related = event.relatedTarget as Node | null;
		if (related && current?.contains(related)) return;
		if (dropTarget === targetDir) dropTarget = null;
	}

	function drop(event: DragEvent, targetDir: string) {
		event.preventDefault();
		const node = dragNode;
		if (!node) return;
		const allowed = canDropInto(node, targetDir);
		const newPath = targetDir ? `${targetDir}/${node.name}` : node.name;
		endDrag();
		if (!allowed || newPath === node.path) return;
		void moveIntoTarget(node, targetDir);
	}

	async function moveIntoTarget(node: TreeNode, targetDir: string) {
		const newPath = targetDir ? `${targetDir}/${node.name}` : node.name;
		const where = targetDir || 'the vault root';
		try {
			if (node.type === 'dir') {
				const result = await api.moveDir(fetch, node.path, newPath, true);
				remapExpanded(node.path, result.path);
				await refreshTree();
				await navigateAfterDirMove(node.path, result.path);
				toast(`Moved ${node.name} to ${where}.`);
				return;
			}
			if (node.type !== 'note' || !node.id) return;
			const result = await api.moveNote(fetch, node.id, newPath, true);
			const links = result.links_rewritten
				? ` ${result.links_rewritten} note${result.links_rewritten === 1 ? '' : 's'} had links rewritten.`
				: '';
			toast(`Moved ${node.name.replace(/\.md$/i, '')} to ${where}.${links}`);
			await refreshTree();
			if (currentPath === node.path) {
				await goto(noteHref(result.note.path), { replaceState: true });
			}
		} catch (error) {
			toast(error instanceof ApiError ? error.message : 'Could not move it.', 'error');
		}
	}

	function remapExpanded(oldPath: string, newPath: string) {
		const affected = [...expanded].filter(
			(path) => path === oldPath || path.startsWith(oldPath + '/')
		);
		if (!affected.length) return;
		const next = new Set(expanded);
		for (const path of affected) {
			next.delete(path);
			next.add(newPath + path.slice(oldPath.length));
		}
		expanded = next;
	}

	async function submitRename(event: SubmitEvent) {
		event.preventDefault();
		if (!renaming || renameBusy) return;
		const name = renameName.trim();
		if (!name) {
			renameError = 'Enter a name.';
			return;
		}
		renameBusy = true;
		renameError = '';
		const oldPath = renaming.path;
		const type = renaming.type;
		const id = renaming.id;
		try {
			if (type === 'dir') {
				const newPath = folderPathForName(name, parentDir(oldPath));
				if (newPath === oldPath) {
					renaming = null;
					return;
				}
				const result = await api.moveDir(fetch, oldPath, newPath, true);
				remapExpanded(oldPath, result.path);
				const notes = result.notes_moved === 1 ? '1 note' : `${result.notes_moved} notes`;
				const links = result.links_rewritten
					? ` ${result.links_rewritten} note${result.links_rewritten === 1 ? '' : 's'} had links rewritten.`
					: '';
				toast(`Renamed to ${result.path}. ${notes} moved.${links}`);
				renaming = null;
				await refreshTree();
				await navigateAfterDirMove(oldPath, result.path);
				return;
			}

			if (type === 'board') {
				const newPath = whiteboardPathForName(name, oldPath);
				if (newPath === oldPath) {
					renaming = null;
					return;
				}
				const result = await api.moveWhiteboard(fetch, oldPath, newPath, true);
				const links = result.links_rewritten
					? ` ${result.links_rewritten} note${result.links_rewritten === 1 ? '' : 's'} had links rewritten.`
					: '';
				toast(`Renamed to ${result.whiteboard.path}.${links}`);
				renaming = null;
				await refreshTree();
				if (boardRoute && currentPath === oldPath) {
					await goto(whiteboardHref(result.whiteboard.path), { replaceState: true });
				}
				return;
			}

			if (!id) {
				renameError = 'This file cannot be renamed here.';
				return;
			}
			const newPath = notePathForName(name, oldPath);
			if (newPath === oldPath) {
				renaming = null;
				return;
			}
			const result = await api.moveNote(fetch, id, newPath, true);
			const links = result.links_rewritten
				? ` ${result.links_rewritten} note${result.links_rewritten === 1 ? '' : 's'} had links rewritten.`
				: '';
			toast(`Moved to ${result.note.path}.${links}`);
			renaming = null;
			await refreshTree();
			if (currentPath === oldPath) {
				await goto(noteHref(result.note.path), { replaceState: true });
			}
		} catch (error) {
			renameError = error instanceof ApiError ? error.message : 'Could not rename it.';
		} finally {
			renameBusy = false;
		}
	}

	async function archiveNode(node: TreeNode) {
		if (archivingPath || isArchivedPath(node.path)) return;
		if (node.type === 'note' && !node.id) {
			toast('This note cannot be archived here.', 'error');
			return;
		}
		const destination = archivePathFor(node.path);
		archivingPath = node.path;
		try {
			if (node.type === 'dir') {
				const result = await api.moveDir(fetch, node.path, destination, true);
				remapExpanded(node.path, result.path);
				await refreshTree();
				await navigateAfterDirMove(node.path, result.path);
				const notes = result.notes_moved === 1 ? '1 note' : `${result.notes_moved} notes`;
				const links = result.links_rewritten
					? ` ${result.links_rewritten} note${result.links_rewritten === 1 ? '' : 's'} had links rewritten.`
					: '';
				toast(`Archived to ${result.path}. ${notes} moved.${links}`);
				return;
			}
			if (node.type === 'board') {
				const result = await api.moveWhiteboard(fetch, node.path, destination, true);
				const links = result.links_rewritten
					? ` ${result.links_rewritten} note${result.links_rewritten === 1 ? '' : 's'} had links rewritten.`
					: '';
				await refreshTree();
				if (boardRoute && currentPath === node.path) {
					await goto(whiteboardHref(result.whiteboard.path), { replaceState: true });
				}
				toast(`Archived to ${result.whiteboard.path}.${links}`);
				return;
			}
			if (node.type !== 'note' || !node.id) return;
			const result = await api.moveNote(fetch, node.id, destination, true);
			const links = result.links_rewritten
				? ` ${result.links_rewritten} note${result.links_rewritten === 1 ? '' : 's'} had links rewritten.`
				: '';
			await refreshTree();
			if (noteRoute && currentPath === node.path) {
				await goto(noteHref(result.note.path), { replaceState: true });
			}
			toast(`Archived to ${result.note.path}.${links}`);
		} catch (error) {
			toast(error instanceof ApiError ? error.message : 'Could not archive it.', 'error');
		} finally {
			archivingPath = null;
		}
	}

	function openDelete(node: TreeNode) {
		if (
			node.type !== 'note' &&
			node.type !== 'board' &&
			node.type !== 'dir' &&
			node.type !== 'image' &&
			node.type !== 'file'
		)
			return;
		deleteTarget = node;
		deleteError = '';
		deleteBusy = false;
		deleteOpen = true;
	}

	async function confirmDelete() {
		if (!deleteTarget || deleteBusy) return;
		const node = deleteTarget;
		deleteBusy = true;
		deleteError = '';
		try {
			let message = `Moved ${nodeLabel(node)} to trash.`;
			if (node.type === 'note') {
				const current = await api.noteByPath(fetch, node.path);
				await api.deleteNote(fetch, current.id, current.etag);
			} else if (node.type === 'board') {
				const current = await api.getWhiteboard(fetch, node.path);
				await api.deleteWhiteboard(fetch, node.path, current.etag);
			} else if (node.type === 'image' || node.type === 'file') {
				const info = await api.attachmentInfo(fetch, node.path);
				await api.deleteAttachment(fetch, node.path, info.etag);
			} else if (node.type === 'dir') {
				const info = await api.dirInfo(fetch, node.path);
				const result = await api.deleteDir(fetch, node.path, info.etag);
				const parts: string[] = [];
				if (result.notes_deleted) {
					parts.push(`${result.notes_deleted} note${result.notes_deleted === 1 ? '' : 's'}`);
				}
				if (result.whiteboards_deleted) {
					parts.push(
						`${result.whiteboards_deleted} whiteboard${result.whiteboards_deleted === 1 ? '' : 's'}`
					);
				}
				if (result.attachments_deleted) {
					parts.push(
						`${result.attachments_deleted} attachment${result.attachments_deleted === 1 ? '' : 's'}`
					);
				}
				message = `Moved folder ${nodeLabel(node)} to trash${parts.length ? ` (${parts.join(', ')})` : ''}.`;
			} else {
				return;
			}
			deleteOpen = false;
			deleteTarget = null;
			toast(message);
			await refreshTree();
			if (
				currentPath === node.path ||
				(node.type === 'dir' && currentPath.startsWith(node.path + '/'))
			) {
				await goto('/notes', { replaceState: true });
			}
		} catch (error) {
			deleteError = error instanceof ApiError ? error.message : 'Could not delete it.';
		} finally {
			deleteBusy = false;
		}
	}

	async function navigateAfterDirMove(oldPath: string, newPath: string) {
		const current = page.params.path ?? '';
		if (current !== oldPath && !current.startsWith(oldPath + '/')) return;
		const next = current === oldPath ? newPath : newPath + current.slice(oldPath.length);
		if (boardRoute) {
			await goto(whiteboardHref(next), { replaceState: true });
		} else {
			await goto(noteHref(next), { replaceState: true });
		}
	}
</script>

<svelte:head><title>{data.me.instance_name || 'lewnotes'}</title></svelte:head>

{#snippet dirActions(node: TreeNode, depth: number)}
	<DropdownMenu.Root>
		<DropdownMenu.Trigger>
			{#snippet child({ props })}
				<Button {...props} variant="ghost" size="icon-xs" aria-label={`Actions for ${node.name}`}>
					<MoreHorizontalIcon />
				</Button>
			{/snippet}
		</DropdownMenu.Trigger>
		<DropdownMenu.Content align="end" class="w-44">
			{#if !isAttachmentsPath(node.path)}
				<DropdownMenu.Item onSelect={() => startCreate(node.path, 'note', depth + 1)}>
					New note
				</DropdownMenu.Item>
				<DropdownMenu.Item onSelect={() => startCreate(node.path, 'whiteboard', depth + 1)}>
					New whiteboard
				</DropdownMenu.Item>
			{/if}
			<DropdownMenu.Item onSelect={() => startCreate(node.path, 'folder', depth + 1)}>
				New folder
			</DropdownMenu.Item>
			<DropdownMenu.Separator />
			<DropdownMenu.Item onSelect={() => startRename(node, depth)}>Rename</DropdownMenu.Item>
			{#if !isArchivedPath(node.path)}
				<DropdownMenu.Item onSelect={() => void archiveNode(node)}>Archive</DropdownMenu.Item>
			{/if}
			<DropdownMenu.Separator />
			<DropdownMenu.Item variant="destructive" onSelect={() => openDelete(node)}>Delete</DropdownMenu.Item>
		</DropdownMenu.Content>
	</DropdownMenu.Root>
{/snippet}

{#snippet noteActions(node: TreeNode, depth: number)}
	<DropdownMenu.Root>
		<DropdownMenu.Trigger>
			{#snippet child({ props })}
				<Button {...props} variant="ghost" size="icon-xs" aria-label={`Actions for ${node.name}`}>
					<MoreHorizontalIcon />
				</Button>
			{/snippet}
		</DropdownMenu.Trigger>
		<DropdownMenu.Content align="end" class="w-40">
			<DropdownMenu.Item onSelect={() => startRename(node, depth)}>Rename</DropdownMenu.Item>
			{#if !isArchivedPath(node.path)}
				<DropdownMenu.Item onSelect={() => void archiveNode(node)}>Archive</DropdownMenu.Item>
			{/if}
			<DropdownMenu.Separator />
			<DropdownMenu.Item variant="destructive" onSelect={() => openDelete(node)}>Delete</DropdownMenu.Item>
		</DropdownMenu.Content>
	</DropdownMenu.Root>
{/snippet}

{#snippet boardActions(node: TreeNode, depth: number)}
	<DropdownMenu.Root>
		<DropdownMenu.Trigger>
			{#snippet child({ props })}
				<Button {...props} variant="ghost" size="icon-xs" aria-label={`Actions for ${node.name}`}>
					<MoreHorizontalIcon />
				</Button>
			{/snippet}
		</DropdownMenu.Trigger>
		<DropdownMenu.Content align="end" class="w-40">
			<DropdownMenu.Item onSelect={() => startRename(node, depth)}>Rename</DropdownMenu.Item>
			{#if !isArchivedPath(node.path)}
				<DropdownMenu.Item onSelect={() => void archiveNode(node)}>Archive</DropdownMenu.Item>
			{/if}
			<DropdownMenu.Separator />
			<DropdownMenu.Item variant="destructive" onSelect={() => openDelete(node)}>Delete</DropdownMenu.Item>
		</DropdownMenu.Content>
	</DropdownMenu.Root>
{/snippet}

{#snippet fileActions(node: TreeNode)}
	<DropdownMenu.Root>
		<DropdownMenu.Trigger>
			{#snippet child({ props })}
				<Button {...props} variant="ghost" size="icon-xs" aria-label={`Actions for ${node.name}`}>
					<MoreHorizontalIcon />
				</Button>
			{/snippet}
		</DropdownMenu.Trigger>
		<DropdownMenu.Content align="end" class="w-40">
			<DropdownMenu.Item variant="destructive" onSelect={() => openDelete(node)}>Delete</DropdownMenu.Item>
		</DropdownMenu.Content>
	</DropdownMenu.Root>
{/snippet}

{#snippet createRow(depth: number)}
	<Sidebar.MenuItem class="px-1 pb-1" style="padding-left: {0.5 + depth * 0.75}rem">
		<form class="flex items-start gap-1" onsubmit={submitCreate}>
			<div class="min-w-0 flex-1">
				<Input
					data-inline-input
					class="h-7 text-sm"
					aria-label={creating?.type === 'folder'
						? 'Folder name'
						: creating?.type === 'whiteboard'
							? 'Whiteboard name'
							: 'Note title'}
					bind:value={createName}
					placeholder={creating?.type === 'folder'
						? 'Folder name'
						: creating?.type === 'whiteboard'
							? 'Whiteboard name'
							: 'Note title'}
					spellcheck="false"
					autocomplete="off"
				/>
				{#if createError}
					<p class="text-destructive mt-1 text-[11px]" role="alert">{createError}</p>
				{/if}
			</div>
			<Button size="xs" type="submit" disabled={createBusy}>Add</Button>
			<Button variant="ghost" size="icon-xs" type="button" aria-label="Cancel" onclick={cancelCreate}>
				<XIcon />
			</Button>
		</form>
	</Sidebar.MenuItem>
{/snippet}

{#snippet renameRow(depth: number)}
	<Sidebar.MenuItem class="px-1 pb-1" style="padding-left: {0.5 + depth * 0.75}rem">
		<form class="flex items-start gap-1" onsubmit={submitRename}>
			<div class="min-w-0 flex-1">
				<Input
					data-inline-input
					class="h-7 text-sm"
					aria-label="New name"
					bind:value={renameName}
					spellcheck="false"
					autocomplete="off"
				/>
				{#if renameError}
					<p class="text-destructive mt-1 text-[11px]" role="alert">{renameError}</p>
				{/if}
			</div>
			<Button size="xs" type="submit" disabled={renameBusy}>Rename</Button>
			<Button variant="ghost" size="icon-xs" type="button" aria-label="Cancel" onclick={cancelRename}>
				<XIcon />
			</Button>
		</form>
	</Sidebar.MenuItem>
{/snippet}

<Sidebar.Provider style="--sidebar-width: 18rem">
	<SidebarAutoClose />
	<Sidebar.Root collapsible="offcanvas">
		<Sidebar.Header class="border-sidebar-border border-b px-3 py-2.5">
			<div class="flex items-center gap-1">
				<Sidebar.MenuButton
					class="min-w-0 flex-1 px-2.5 font-semibold tracking-tight"
					title="All notes"
					aria-label={`${data.me.instance_name || 'lewnotes'} — all notes`}
				>
					{#snippet child({ props })}
						<a {...props} href="/notes">
							<span class="truncate">{data.me.instance_name || 'lewnotes'}</span>
						</a>
					{/snippet}
				</Sidebar.MenuButton>
				<Sidebar.Trigger class="md:hidden" />
			</div>
		</Sidebar.Header>

		<div class="space-y-1 px-3 pt-3">
			<Button
				variant="outline"
				class="h-8 w-full min-w-0 justify-between px-2.5 text-xs font-normal"
				onclick={() => (searchOpen = true)}
			>
				<span>Search</span>
				<Kbd class="border border-border bg-muted text-foreground text-[10px]">
					{isMac ? '⌘K' : 'Alt K'}
				</Kbd>
			</Button>
			<Button
				href="/todos"
				variant={page.url.pathname === '/todos' ? 'secondary' : 'ghost'}
				class="h-8 w-full justify-start gap-2 px-2.5 text-xs font-normal"
				aria-current={page.url.pathname === '/todos' ? 'page' : undefined}
			>
				<ListTodoIcon class="size-3.5" />
				<span>Todos</span>
			</Button>
			<Button
				href="/projects"
				variant={page.url.pathname === '/projects' ? 'secondary' : 'ghost'}
				class="h-8 w-full justify-start gap-2 px-2.5 text-xs font-normal"
				aria-current={page.url.pathname === '/projects' ? 'page' : undefined}
			>
				<BriefcaseIcon class="size-3.5" />
				<span>Projects</span>
			</Button>
			<Button
				href="/trash"
				variant={page.url.pathname === '/trash' ? 'secondary' : 'ghost'}
				class="h-8 w-full justify-start gap-2 px-2.5 text-xs font-normal"
				aria-current={page.url.pathname === '/trash' ? 'page' : undefined}
			>
				<TrashIcon class="size-3.5" />
				<span>Trash</span>
			</Button>
		</div>

		<Sidebar.Content class="px-2 pb-4">
			{#if dirPaths.length}
				<div class="flex justify-end px-1 pb-1">
					<Button
						variant="ghost"
						size="xs"
						class="text-muted-foreground hover:text-foreground h-6 px-1.5 text-[11px] font-normal"
						onclick={toggleAllFolders}
					>
						{allCollapsed ? 'Expand all' : 'Collapse all'}
					</Button>
				</div>
			{/if}
			<Sidebar.Group class="p-0">
				<Sidebar.Menu class="gap-0">
					{#if creating?.parent === ''}
						{@render createRow(0)}
					{/if}
					{#each items as item (item.node.path)}
						{@const node = item.node}
						{#if node.type === 'dir'}
							{#if renaming?.path === node.path}
								{@render renameRow(item.depth)}
							{:else}
								<Sidebar.MenuItem
									class="group/row flex items-center gap-1 rounded-md py-1 pr-1 {dropTarget === node.path
										? 'bg-sidebar-accent'
										: ''}"
									style="padding-left: {0.5 + item.depth * 0.75}rem"
									draggable="true"
									ondragstart={(event) => startDrag(event, node)}
									ondragend={endDrag}
									ondragover={(event) => dragOver(event, node.path)}
									ondragleave={(event) => dragLeave(event, node.path)}
									ondrop={(event) => drop(event, node.path)}
								>
									<button
										type="button"
										data-sidebar-folder={node.path}
										class="flex min-w-0 flex-1 items-center gap-1 text-left text-sm"
										aria-expanded={node.children?.length ? expanded.has(node.path) : undefined}
										onclick={() => toggleFolder(node.path)}
									>
										{#if node.children?.length}
											{#if expanded.has(node.path)}
												<ChevronDownIcon class="text-muted-foreground size-3 shrink-0" />
											{:else}
												<ChevronRightIcon class="text-muted-foreground size-3 shrink-0" />
											{/if}
										{:else}
											<span class="size-3 shrink-0"></span>
										{/if}
										{#if node.children?.length && expanded.has(node.path)}
											<FolderOpenIcon class="text-muted-foreground size-4 shrink-0" />
										{:else}
											<FolderIcon class="text-muted-foreground size-4 shrink-0" />
										{/if}
										<span class="min-w-0 flex-1 truncate">
											{node.name}
										</span>
									</button>
									<div
										class="flex items-center gap-0.5 opacity-100 md:opacity-0 md:group-focus-within/row:opacity-100 md:group-hover/row:opacity-100"
									>
										{@render dirActions(node, item.depth)}
									</div>
								</Sidebar.MenuItem>
							{/if}
							{#if creating?.parent === node.path}
								{@render createRow(item.depth + 1)}
							{/if}
						{:else if node.type === 'note'}
							{#if renaming?.path === node.path}
								{@render renameRow(item.depth)}
							{:else}
								<Sidebar.MenuItem
									class="group/row flex items-center gap-1 pr-1 {dragNode?.path === node.path
										? 'opacity-50'
										: ''}"
									draggable="true"
									ondragstart={(event) => startDrag(event, node)}
									ondragend={endDrag}
								>
									<Sidebar.MenuButton
										class="min-w-0 flex-1"
										style="padding-left: {0.5 + item.depth * 0.75}rem"
									>
										{#snippet child({ props })}
											<a {...props} href={noteHref(node.path)} draggable="false">
												{#if node.todo}
													<ListTodoIcon class="text-muted-foreground" />
												{:else}
													<FileTextIcon class="text-muted-foreground" />
												{/if}
												<span class="truncate">{node.name.replace(/\.md$/i, '')}</span>
											</a>
										{/snippet}
									</Sidebar.MenuButton>
									<div
										class="flex items-center opacity-100 md:opacity-0 md:group-focus-within/row:opacity-100 md:group-hover/row:opacity-100"
									>
										{@render noteActions(node, item.depth)}
									</div>
								</Sidebar.MenuItem>
							{/if}
						{:else if node.type === 'board'}
							{#if renaming?.path === node.path}
								{@render renameRow(item.depth)}
							{:else}
								<Sidebar.MenuItem class="group/row flex items-center gap-1 pr-1">
									<Sidebar.MenuButton
										class="min-w-0 flex-1"
										style="padding-left: {0.5 + item.depth * 0.75}rem"
									>
										{#snippet child({ props })}
											<a {...props} href={whiteboardHref(node.path)} draggable="false">
												<PresentationIcon class="text-muted-foreground" />
												<span class="truncate">{node.name.replace(/\.excalidraw$/i, '')}</span>
											</a>
										{/snippet}
									</Sidebar.MenuButton>
									<div
										class="flex items-center opacity-100 md:opacity-0 md:group-focus-within/row:opacity-100 md:group-hover/row:opacity-100"
									>
										{@render boardActions(node, item.depth)}
									</div>
								</Sidebar.MenuItem>
							{/if}
						{:else}
							<Sidebar.MenuItem class="group/row flex items-center gap-1 pr-1">
								<a
									class="text-muted-foreground hover:bg-sidebar-accent hover:text-sidebar-accent-foreground flex min-w-0 flex-1 items-center justify-between gap-2 rounded-md px-2 py-1.5 text-sm transition-colors"
									style="padding-left: {0.5 + item.depth * 0.75}rem"
									href={fileHref(node.path)}
									target="_blank"
									rel="noreferrer"
								>
									<span class="truncate">{node.name}</span>
									<span class="text-[10px] uppercase">{node.type}</span>
								</a>
								<div
									class="flex items-center opacity-100 md:opacity-0 md:group-focus-within/row:opacity-100 md:group-hover/row:opacity-100"
								>
									{@render fileActions(node)}
								</div>
							</Sidebar.MenuItem>
						{/if}
					{/each}
					{#if dragNode && parentDir(dragNode.path) !== ''}
						<Sidebar.MenuItem class="px-1 pt-1">
							<div
								role="group"
								aria-label="Drop here to move to the vault root"
								class="rounded-md border border-dashed px-2 py-1.5 text-center text-[11px] transition-colors {dropTarget ===
								''
									? 'border-sidebar-accent bg-sidebar-accent text-sidebar-accent-foreground'
									: 'border-sidebar-border text-muted-foreground'}"
								ondragover={(event) => dragOver(event, '')}
								ondragleave={(event) => dragLeave(event, '')}
								ondrop={(event) => drop(event, '')}
							>
								Move to vault root
							</div>
						</Sidebar.MenuItem>
					{/if}
				</Sidebar.Menu>
				{#if items.length === 0 && !creating}
					<p class="text-muted-foreground px-3 py-6 text-sm">The vault is empty.</p>
				{/if}
			</Sidebar.Group>
		</Sidebar.Content>

		<Sidebar.Footer class="border-sidebar-border border-t">
			<Sidebar.Menu class="gap-0.5">
				<Sidebar.MenuItem>
					<Sidebar.MenuButton
						size="sm"
						class="text-muted-foreground hover:text-foreground"
						aria-haspopup="dialog"
						tooltipContent="Settings"
						onclick={() => (settingsOpen = true)}
					>
						<SettingsIcon />
						<span>Settings</span>
					</Sidebar.MenuButton>
				</Sidebar.MenuItem>
				<Sidebar.MenuItem>
					<Sidebar.MenuButton
						size="sm"
						class="text-muted-foreground hover:text-foreground"
						tooltipContent={loggingOut ? 'Signing out…' : 'Sign out'}
					>
						{#snippet child({ props })}
							<button {...props} type="button" onclick={logout} disabled={loggingOut}>
								<LogOutIcon />
								<span>{loggingOut ? 'Signing out…' : 'Sign out'}</span>
							</button>
						{/snippet}
					</Sidebar.MenuButton>
				</Sidebar.MenuItem>
			</Sidebar.Menu>
		</Sidebar.Footer>
	</Sidebar.Root>

	<Sidebar.Inset class={boardRoute ? 'h-dvh min-w-0 overflow-hidden' : 'min-w-0'}>
		<header
			class="border-border bg-background/95 sticky top-0 z-30 flex items-center gap-2 border-b px-3 py-2 backdrop-blur md:hidden"
		>
			<Sidebar.Trigger />
			<a class="min-w-0 flex-1 truncate font-semibold tracking-tight" href="/notes">
				{data.me.instance_name || 'lewnotes'}
			</a>
			<Button variant="ghost" size="sm" onclick={() => (searchOpen = true)}>Search</Button>
		</header>

		<div
			class={boardRoute
				? 'flex min-h-0 flex-1 flex-col'
				: noteRoute
					? 'mx-auto max-w-4xl px-4 py-6 sm:px-10 sm:py-10'
					: 'mx-auto max-w-3xl px-5 py-8 sm:px-8 sm:py-12'}
		>
			{@render children()}
		</div>
	</Sidebar.Inset>
</Sidebar.Provider>

<Dialog.Root bind:open={deleteOpen}>
	<Dialog.Content class="sm:max-w-md">
		<Dialog.Header>
			<Dialog.Title>Delete {deleteKind}?</Dialog.Title>
			<Dialog.Description>
				{#if deleteTarget?.type === 'dir'}
					“{nodeLabel(deleteTarget)}” and everything inside it will be moved to
					<code class="font-mono text-xs">.lewnotes/trash</code> on the server.
				{:else}
					“{deleteTarget ? nodeLabel(deleteTarget) : ''}” will be moved to
					<code class="font-mono text-xs">.lewnotes/trash</code> on the server.
				{/if}
			</Dialog.Description>
		</Dialog.Header>
		{#if deleteError}
			<p class="text-destructive text-sm" role="alert">{deleteError}</p>
		{/if}
		<Dialog.Footer>
			<Dialog.Close class={buttonVariants({ variant: 'outline' })}>Cancel</Dialog.Close>
			<Button variant="destructive" disabled={deleteBusy} onclick={confirmDelete}>
				{deleteBusy ? 'Deleting…' : `Delete ${deleteKind}`}
			</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>

<SearchPalette bind:open={searchOpen} onchanged={refreshTree} onsignout={logout} />
<SettingsDialog bind:open={settingsOpen} />
<Toaster position="bottom-right" richColors closeButton />
