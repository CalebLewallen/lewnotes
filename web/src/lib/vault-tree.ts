import { getContext, setContext } from 'svelte';

import type { TreeNode } from './api';

const VAULT_TREE = Symbol('lewnotes.vault-tree');

export function provideVaultTree(getTree: () => TreeNode[]): void {
  setContext(VAULT_TREE, getTree);
}

export function useVaultTree(): () => TreeNode[] {
  return getContext<() => TreeNode[]>(VAULT_TREE) ?? (() => []);
}

export function notePaths(nodes: TreeNode[], out: string[] = []): string[] {
  for (const node of nodes) {
    if (node.type === 'note') out.push(node.path);
    else if (node.type === 'dir' && node.children?.length) notePaths(node.children, out);
  }
  return out;
}

export function boardPaths(nodes: TreeNode[], out: string[] = []): string[] {
  for (const node of nodes) {
    if (node.type === 'board') out.push(node.path);
    else if (node.type === 'dir' && node.children?.length) boardPaths(node.children, out);
  }
  return out;
}

export type LinkTargetType = 'note' | 'whiteboard' | 'attachment';

export interface LinkTarget {
  path: string;
  type: LinkTargetType;
}

/** Typed wikilink/embed completion targets collected from the vault tree. */
export function linkTargets(nodes: TreeNode[], out: LinkTarget[] = []): LinkTarget[] {
  for (const node of nodes) {
    if (node.type === 'note') out.push({ path: node.path, type: 'note' });
    else if (node.type === 'board') out.push({ path: node.path, type: 'whiteboard' });
    else if (node.type === 'image' || node.type === 'file') {
      out.push({ path: node.path, type: 'attachment' });
    }
    if (node.type === 'dir' && node.children?.length) linkTargets(node.children, out);
  }
  return out;
}

/** Resolve an .excalidraw link target by exact path, suffix, or unique basename. */
export function resolveBoardPath(nodes: TreeNode[], target: string): string | null {
  const wanted = target.trim().replaceAll('\\', '/').replace(/^\/+/, '').toLowerCase();
  if (!wanted) return null;
  const paths = boardPaths(nodes);
  const exact = paths.filter((path) => {
    const withoutExt = path.replace(/\.excalidraw$/i, '').toLowerCase();
    return path.toLowerCase() === wanted || withoutExt === wanted;
  });
  if (exact.length === 1) return exact[0];
  const suffix = paths.filter((path) => {
    const withoutExt = path.replace(/\.excalidraw$/i, '').toLowerCase();
    const base = withoutExt.slice(withoutExt.lastIndexOf('/') + 1);
    return (
      withoutExt.endsWith('/' + wanted) ||
      path.toLowerCase().endsWith('/' + wanted) ||
      (!wanted.includes('/') && base === wanted.replace(/\.excalidraw$/i, ''))
    );
  });
  return suffix.length === 1 ? suffix[0] : null;
}
