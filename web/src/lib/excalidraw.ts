// Lazy Excalidraw mount helper. The React package and its CSS stay out of the
// initial bundle; only notes with embeds or the /w editor load them.
import type {
	ExcalidrawImperativeAPI,
	ExcalidrawInitialDataState
} from '@excalidraw/excalidraw/types';

import type { WhiteboardScene } from './api';
import { resolvedTheme, subscribeResolvedTheme } from './theme.svelte.js';

export interface MountExcalidrawOptions {
	container: HTMLElement;
	initialScene: WhiteboardScene;
	viewMode?: boolean;
	onChange?: (scene: WhiteboardScene, serialized: string) => void;
}

export interface MountedExcalidraw {
	getScene(): WhiteboardScene;
	serialize(): string;
	destroy(): void;
}

type Modules = {
	React: typeof import('react');
	ReactDOM: typeof import('react-dom/client');
	Excalidraw: typeof import('@excalidraw/excalidraw').Excalidraw;
	serializeAsJSON: typeof import('@excalidraw/excalidraw').serializeAsJSON;
};

let loading: Promise<Modules> | null = null;

function loadExcalidraw(): Promise<Modules> {
	if (!loading) {
		if (typeof window !== 'undefined') {
			(window as unknown as { EXCALIDRAW_ASSET_PATH?: string }).EXCALIDRAW_ASSET_PATH =
				'/excalidraw/';
		}
		loading = Promise.all([
			import('react'),
			import('react-dom/client'),
			import('@excalidraw/excalidraw'),
			import('@excalidraw/excalidraw/index.css')
		])
			.then(([React, ReactDOM, excalidraw]) => ({
				React,
				ReactDOM,
				Excalidraw: excalidraw.Excalidraw,
				serializeAsJSON: excalidraw.serializeAsJSON
			}))
			.catch((error) => {
				loading = null;
				throw error;
			});
	}
	return loading;
}

function initialData(scene: WhiteboardScene): ExcalidrawInitialDataState {
	const elements = Array.isArray(scene.elements) ? scene.elements : [];
	const appState =
		scene.appState && typeof scene.appState === 'object' && !Array.isArray(scene.appState)
			? scene.appState
			: {};
	const files =
		scene.files && typeof scene.files === 'object' && !Array.isArray(scene.files)
			? scene.files
			: {};
	return { elements, appState, files } as unknown as ExcalidrawInitialDataState;
}

function parseScene(serialized: string): WhiteboardScene {
	try {
		const parsed = JSON.parse(serialized) as WhiteboardScene;
		if (parsed && parsed.type === 'excalidraw' && Array.isArray(parsed.elements)) return parsed;
	} catch {
		// Fall through to an empty but valid scene.
	}
	return { type: 'excalidraw', elements: [], appState: {}, files: {} };
}

function nextFrame(): Promise<void> {
	return new Promise((resolve) => requestAnimationFrame(() => resolve()));
}

async function fitScene(instance: ExcalidrawImperativeAPI, isDestroyed: () => boolean): Promise<void> {
	for (let attempt = 0; attempt < 60; attempt++) {
		if (isDestroyed()) return;
		const state = instance.getAppState();
		if (!state.isLoading && state.width > 0 && state.height > 0) break;
		await nextFrame();
	}
	if (isDestroyed()) return;
	const elements = instance.getSceneElements().filter((element) => !element.isDeleted);
	if (elements.length > 0) {
		instance.scrollToContent(elements, { fitToContent: true, animate: false });
	}
}

function withTimeout<T>(promise: Promise<T>, ms: number): Promise<T> {
	return new Promise<T>((resolve, reject) => {
		const timer = setTimeout(() => reject(new Error('Excalidraw took too long to load.')), ms);
		promise.then(
			(value) => {
				clearTimeout(timer);
				resolve(value);
			},
			(error) => {
				clearTimeout(timer);
				reject(error);
			}
		);
	});
}

export async function mountExcalidraw(options: MountExcalidrawOptions): Promise<MountedExcalidraw> {
	const { React, ReactDOM, Excalidraw, serializeAsJSON } = await loadExcalidraw();
	const root = ReactDOM.createRoot(options.container);
	let api: ExcalidrawImperativeAPI | null = null;
	let resolveReady!: (instance: ExcalidrawImperativeAPI) => void;
	const ready = new Promise<ExcalidrawImperativeAPI>((resolve) => {
		resolveReady = resolve;
	});
	let destroyed = false;
	let lastScene: WhiteboardScene | null = null;
	const initial = initialData(options.initialScene);
	let currentTheme = resolvedTheme();
	let unsubscribeTheme: (() => void) | null = null;

	const snapshot = (instance: ExcalidrawImperativeAPI): WhiteboardScene => {
		const serialized = serializeAsJSON(
			instance.getSceneElements(),
			instance.getAppState(),
			instance.getFiles(),
			'local'
		);
		return parseScene(serialized);
	};

	// Re-render with the new theme prop when the app switches light/dark. The
	// stable initialData keeps the scene mounted instead of resetting it.
	const render = () => {
		root.render(
			React.createElement(Excalidraw, {
				initialData: initial,
				viewModeEnabled: options.viewMode ?? false,
				theme: currentTheme,
				excalidrawAPI: (instance: ExcalidrawImperativeAPI) => {
					api = instance;
					resolveReady(instance);
				},
				UIOptions: {
					canvasActions: {
						toggleTheme: false,
						...(options.viewMode
							? { export: false, loadScene: false, saveToActiveFile: false, saveAsImage: false }
							: {})
					}
				},
				onChange: (elements, appState, files) => {
					if (destroyed || options.viewMode || !options.onChange) return;
					const serialized = serializeAsJSON(elements, appState, files, 'local');
					lastScene = parseScene(serialized);
					options.onChange(lastScene, serialized);
				}
			})
		);
	};

	render();
	unsubscribeTheme = subscribeResolvedTheme((theme) => {
		if (destroyed || theme === currentTheme) return;
		currentTheme = theme;
		render();
	});

	try {
		api = await withTimeout(ready, 15000);
	} catch (error) {
		unsubscribeTheme();
		unsubscribeTheme = null;
		root.unmount();
		throw error;
	}

	if (options.viewMode) {
		void fitScene(api, () => destroyed);
	}

	return {
		getScene() {
			if (api) return snapshot(api);
			return lastScene ?? { type: 'excalidraw', elements: [], appState: {}, files: {} };
		},
		serialize() {
			if (!api) return '';
			return serializeAsJSON(
				api.getSceneElements(),
				api.getAppState(),
				api.getFiles(),
				'local'
			);
		},
		destroy() {
			destroyed = true;
			unsubscribeTheme?.();
			unsubscribeTheme = null;
			root.unmount();
		}
	};
}
