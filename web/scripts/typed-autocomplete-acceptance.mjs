#!/usr/bin/env node
// Browser acceptance coverage for typed wikilink autocomplete and the command
// palette. Run from web/ with `npm run test:browser` after rebuilding the
// embedded SPA (`bash scripts/build-web.sh`). Uses a throwaway server, temporary
// vault/data, raw CDP, and system Chromium (override with LEWNOTES_CHROMIUM).

import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const webDir = path.resolve(scriptDir, '..');
const repoRoot = path.resolve(webDir, '..');
const serverDir = path.join(repoRoot, 'server');

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function waitFor(fn, label, timeout = 30000) {
  const started = Date.now();
  let last;
  while (Date.now() - started < timeout) {
    try {
      last = await fn();
      if (last) return last;
    } catch (error) {
      last = error;
    }
    await sleep(150);
  }
  throw new Error(`Timed out waiting for ${label}; last=${String(last)}`);
}

function freePort() {
  return new Promise((resolve, reject) => {
    const server = net.createServer();
    server.on('error', reject);
    server.listen(0, '127.0.0.1', () => {
      const { port } = server.address();
      server.close(() => resolve(port));
    });
  });
}

function findChromium() {
  const candidates = [
    process.env.LEWNOTES_CHROMIUM,
    process.env.CHROMIUM_BIN,
    '/usr/bin/chromium',
    '/usr/bin/chromium-browser',
    '/usr/bin/google-chrome',
    '/usr/bin/google-chrome-stable'
  ].filter(Boolean);
  for (const candidate of candidates) {
    try {
      fs.accessSync(candidate, fs.constants.X_OK);
      return candidate;
    } catch {}
  }
  const which = spawnSync('which', ['chromium'], { encoding: 'utf8' });
  if (which.status === 0 && which.stdout.trim()) return which.stdout.trim();
  throw new Error('Chromium not found; set LEWNOTES_CHROMIUM to a Chromium/Chrome executable');
}

async function stopProcess(child) {
  if (!child || child.exitCode !== null) return;
  const exited = new Promise((resolve) => child.once('exit', resolve));
  const sent = child.kill('SIGTERM');
  if (sent) await Promise.race([exited, sleep(2000)]);
  if (child.exitCode === null) child.kill('SIGKILL');
}

const tempDir = fs.mkdtempSync(path.join(os.tmpdir(), 'lewnotes-browser-acceptance-'));
let server;
let chromium;
let ws;
let serverOutput = '';
const exceptions = [];
const screenshotDir = process.env.LEWNOTES_SCREENSHOT_DIR
  ? path.resolve(process.env.LEWNOTES_SCREENSHOT_DIR)
  : '';
let exitCode = 0;

try {
  const distIndex = path.join(serverDir, 'internal/webui/dist/index.html');
  if (!fs.existsSync(distIndex)) {
    throw new Error('Embedded SPA not found; run `bash scripts/build-web.sh` from the repo root first');
  }

  const serverBinary = path.join(tempDir, 'lewnotes-core');
  const build = spawnSync('go', ['build', '-o', serverBinary, './cmd/lewnotes-core'], {
    cwd: serverDir,
    encoding: 'utf8'
  });
  if (build.status !== 0 || !fs.existsSync(serverBinary)) {
    throw new Error(`go build failed:\n${build.stderr || build.stdout}`);
  }

  const vaultDir = path.join(tempDir, 'vault');
  const dataDir = path.join(tempDir, 'data');
  const profileDir = path.join(tempDir, 'chromium-profile');
  fs.mkdirSync(path.join(vaultDir, 'inbox'), { recursive: true });
  fs.mkdirSync(path.join(vaultDir, 'attachments'), { recursive: true });
  fs.mkdirSync(dataDir, { recursive: true });
  fs.mkdirSync(profileDir, { recursive: true });
  if (screenshotDir) fs.mkdirSync(screenshotDir, { recursive: true });
  fs.writeFileSync(path.join(vaultDir, 'inbox', 'Kitchen.md'), '# Kitchen\n\nA note.\n');
  fs.writeFileSync(path.join(vaultDir, 'inbox', 'Preview.md'), '# Preview\n\n');
  fs.writeFileSync(
    path.join(vaultDir, 'inbox', 'Plan.excalidraw'),
    JSON.stringify({
      type: 'excalidraw',
      version: 2,
      source: 'acceptance',
      elements: [],
      appState: {},
      files: {}
    })
  );
  fs.mkdirSync(path.join(vaultDir, 'projects'), { recursive: true });
  fs.writeFileSync(path.join(vaultDir, 'projects', 'Brief.md'), '# Brief\n\nProject brief.\n');
  fs.writeFileSync(
    path.join(vaultDir, 'projects', 'Diagram.excalidraw'),
    JSON.stringify({
      type: 'excalidraw',
      version: 2,
      source: 'acceptance',
      elements: [],
      appState: {},
      files: {}
    })
  );
  fs.writeFileSync(
    path.join(vaultDir, 'attachments', 'sketch.png'),
    Buffer.from(
      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Wl2nWQAAAAASUVORK5CYII=',
      'base64'
    )
  );

  const serverPort = await freePort();
  const cdpPort = await freePort();
  const base = `http://127.0.0.1:${serverPort}`;
  server = spawn(
    serverBinary,
    ['-listen', `127.0.0.1:${serverPort}`, '-vault', vaultDir, '-data-dir', dataDir],
    { stdio: ['ignore', 'pipe', 'pipe'] }
  );
  server.stdout.on('data', (chunk) => (serverOutput += chunk));
  server.stderr.on('data', (chunk) => (serverOutput += chunk));

  await waitFor(async () => {
    const response = await fetch(`${base}/api/v1/health`);
    return response.ok;
  }, 'server health');

  chromium = spawn(
    findChromium(),
    [
      '--headless=new',
      '--no-sandbox',
      '--disable-gpu',
      '--disable-dev-shm-usage',
      '--hide-scrollbars',
      `--remote-debugging-port=${cdpPort}`,
      `--user-data-dir=${profileDir}`,
      '--window-size=1280,900',
      'about:blank'
    ],
    { stdio: 'ignore' }
  );

  const target = await waitFor(async () => {
    const response = await fetch(`http://127.0.0.1:${cdpPort}/json/list`);
    return response.ok ? (await response.json()).find((item) => item.type === 'page') : null;
  }, 'Chromium page target');

  ws = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((resolve, reject) => {
    ws.addEventListener('open', resolve, { once: true });
    ws.addEventListener('error', reject, { once: true });
  });

  let nextId = 0;
  const pending = new Map();
  const listeners = new Map();
  ws.addEventListener('message', (event) => {
    const message = JSON.parse(event.data);
    if (message.id) {
      const entry = pending.get(message.id);
      if (!entry) return;
      pending.delete(message.id);
      if (message.error) entry.reject(new Error(JSON.stringify(message.error)));
      else entry.resolve(message.result);
      return;
    }
    if (message.method === 'Runtime.exceptionThrown') {
      const details = message.params.exceptionDetails;
      exceptions.push(details?.exception?.description ?? details?.text ?? 'unknown exception');
    }
    for (const listener of listeners.get(message.method) ?? []) listener(message.params);
  });

  function send(method, params = {}) {
    const id = ++nextId;
    return new Promise((resolve, reject) => {
      pending.set(id, { resolve, reject });
      ws.send(JSON.stringify({ id, method, params }));
    });
  }

  function once(method, timeout = 30000) {
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => reject(new Error(`Timed out waiting for ${method}`)), timeout);
      const listener = (params) => {
        clearTimeout(timer);
        listeners.set(
          method,
          (listeners.get(method) ?? []).filter((item) => item !== listener)
        );
        resolve(params);
      };
      listeners.set(method, [...(listeners.get(method) ?? []), listener]);
    });
  }

  async function evaluate(expression) {
    const result = await send('Runtime.evaluate', {
      expression,
      awaitPromise: true,
      returnByValue: true
    });
    if (result.exceptionDetails) {
      throw new Error(
        result.exceptionDetails.exception?.description ?? result.exceptionDetails.text
      );
    }
    return result.result?.value;
  }

  async function navigate(url) {
    const loaded = once('Page.loadEventFired');
    await send('Page.navigate', { url });
    await loaded;
  }

  async function screenshot(name) {
    if (!screenshotDir) return;
    const { data } = await send('Page.captureScreenshot', { format: 'png' });
    fs.writeFileSync(path.join(screenshotDir, name), Buffer.from(data, 'base64'));
  }

  async function key(keyName, code, keyCode, modifiers = 0) {
    await send('Input.dispatchKeyEvent', {
      type: 'rawKeyDown',
      key: keyName,
      code,
      windowsVirtualKeyCode: keyCode,
      nativeVirtualKeyCode: keyCode,
      modifiers
    });
    await send('Input.dispatchKeyEvent', {
      type: 'keyUp',
      key: keyName,
      code,
      windowsVirtualKeyCode: keyCode,
      nativeVirtualKeyCode: keyCode,
      modifiers
    });
  }

  const editorLines = () =>
    evaluate(`[...document.querySelectorAll('.cm-line')].map((line) => line.textContent)`);

  async function newLineInput(text) {
    await key('End', 'End', 35);
    await key('Enter', 'Enter', 13);
    await send('Input.insertText', { text });
  }

  async function acceptCompletion(expectedLabel) {
    await waitFor(async () => {
      const labels = await evaluate(
        `[...document.querySelectorAll('.cm-tooltip-autocomplete .cm-completionLabel')].map((el) => el.textContent)`
      );
      return labels.length === 1 && labels[0] === expectedLabel;
    }, `single completion ${expectedLabel}`);
    // CodeMirror ignores completion keys for interactionDelay (75 ms) after
    // the list changes; wait so Enter accepts instead of inserting a newline.
    await sleep(150);
    await key('Enter', 'Enter', 13);
    await sleep(200);
  }

  async function expectLine(text) {
    await waitFor(async () => (await editorLines()).includes(text), `editor line ${text}`);
  }

  await send('Page.enable');
  await send('Runtime.enable');
  await navigate(`${base}/setup`);
  await waitFor(() => evaluate(`Boolean(document.querySelector('#setup-password'))`), 'setup form');
  await evaluate(`(() => {
    const set = (selector, value) => {
      const input = document.querySelector(selector);
      const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
      setter.call(input, value);
      input.dispatchEvent(new Event('input', { bubbles: true }));
    };
    set('#setup-instance', 'acceptance');
    set('#setup-password', 'acceptance-password-123');
    set('#setup-confirm', 'acceptance-password-123');
    return true;
  })()`);
  await waitFor(
    () => evaluate(`document.querySelector('button[type="submit"]')?.disabled === false`),
    'enabled setup button'
  );
  await evaluate(`document.querySelector('button[type="submit"]').click()`);
  await waitFor(
    () => evaluate(`location.pathname !== '/setup' && !document.querySelector('#setup-password')`),
    'setup redirect'
  );
  await waitFor(
    () =>
      evaluate(
        `[...document.querySelectorAll('button')].some((button) => button.textContent.trim() === 'Search')`
      ),
    'app shell'
  );

  const mac = await evaluate(
    `/Mac|iPhone|iPad|iPod/.test(navigator.platform + ' ' + navigator.userAgent)`
  );
  await key('k', 'KeyK', 75, mac ? 4 : 1);
  await waitFor(
    () => evaluate(`Boolean(document.querySelector('[data-slot="command-input"]'))`),
    'command palette input'
  );
  const paletteCopy = await evaluate(`(() => {
    const input = document.querySelector('[data-slot="command-input"]');
    const dialog = input?.closest('[data-slot="dialog-content"]');
    return {
      focused: document.activeElement === input,
      placeholder: input?.getAttribute('placeholder') ?? '',
      status: dialog?.textContent ?? ''
    };
  })()`);
  if (!paletteCopy.focused) throw new Error('Command palette input did not take focus');
  if (!paletteCopy.placeholder.includes('whiteboards')) {
    throw new Error(`Command palette placeholder omits whiteboards: ${paletteCopy.placeholder}`);
  }
  if (!paletteCopy.status.includes('Search notes, whiteboards, todos, or run a command')) {
    throw new Error('Command palette footer copy omits whiteboards');
  }

  await send('Input.insertText', { text: 'Plan' });
  const paletteHit = await waitFor(async () => {
    const hit = await evaluate(`(() => {
      const item = [...document.querySelectorAll('[data-slot="command-item"]')].find((el) =>
        el.textContent.includes('inbox/Plan.excalidraw')
      );
      if (!item) return null;
      return {
        title: item.querySelector('.text-sm.font-medium')?.textContent.trim() ?? '',
        type: item.querySelector('.tracking-wider.uppercase')?.textContent.trim() ?? '',
        path: item.querySelector('.font-mono')?.textContent.trim() ?? '',
        marks: [...item.querySelectorAll('mark')].map((mark) => mark.textContent),
        selected: item.hasAttribute('data-selected')
      };
    })()`);
    return hit?.selected ? hit : null;
  }, 'selected whiteboard result in command palette');
  if (
    paletteHit.title !== 'Plan' ||
    paletteHit.type !== 'whiteboard' ||
    paletteHit.path !== 'inbox/Plan.excalidraw' ||
    !paletteHit.marks.includes('Plan')
  ) {
    throw new Error(`Unexpected whiteboard palette hit: ${JSON.stringify(paletteHit)}`);
  }

  await key('Enter', 'Enter', 13);
  await waitFor(
    () => evaluate(`location.pathname === '/w/inbox/Plan.excalidraw'`),
    'whiteboard route from command palette'
  );
  await waitFor(
    () => evaluate(`document.querySelector('h1')?.textContent?.trim() === 'Plan'`),
    'whiteboard editor title'
  );
  const paletteNavigatedTo = await evaluate(`location.pathname`);

  await navigate(`${base}/n/inbox/Preview.md`);
  await waitFor(() => evaluate(`Boolean(document.querySelector('.cm-content'))`), 'note editor');
  const focused = await evaluate(`(() => {
    const editor = document.querySelector('.cm-content');
    editor.focus();
    return document.activeElement === editor;
  })()`);
  if (!focused) throw new Error('Note editor did not take focus');
  await key('End', 'End', 35, 2);

  await newLineInput('[[');
  const items = await waitFor(async () => {
    const current = await evaluate(`(() => {
      return [...document.querySelectorAll('.cm-tooltip-autocomplete li')].map((li) => {
        const icon = li.querySelector('.cm-completionIcon');
        const iconStyle = icon ? getComputedStyle(icon, '::after') : null;
        return {
          label: li.querySelector('.cm-completionLabel')?.textContent ?? '',
          detail: li.querySelector('.cm-completionDetail')?.textContent ?? '',
          iconClass: icon?.className ?? '',
          iconText: (iconStyle?.content ?? '').replace(/^["']|["']$/g, ''),
          iconColor: iconStyle?.color ?? ''
        };
      });
    })()`);
    return current.length === 6 ? current : null;
  }, 'six typed completion items');

  const expected = [
    {
      label: 'inbox/Kitchen',
      detail: 'note · inbox',
      type: 'note',
      iconText: 'N'
    },
    {
      label: 'inbox/Plan.excalidraw',
      detail: 'whiteboard · inbox',
      type: 'whiteboard',
      iconText: 'W'
    },
    {
      label: 'attachments/sketch.png',
      detail: 'attachment · attachments',
      type: 'attachment',
      iconText: 'A'
    },
    {
      label: 'projects/Brief',
      detail: 'note · projects',
      type: 'note',
      iconText: 'N'
    },
    {
      label: 'projects/Diagram.excalidraw',
      detail: 'whiteboard · projects',
      type: 'whiteboard',
      iconText: 'W'
    }
  ];
  for (const target of expected) {
    const item = items.find((entry) => entry.label === target.label);
    if (!item) throw new Error(`Missing completion item ${target.label}`);
    if (item.detail !== target.detail) {
      throw new Error(`Wrong detail for ${target.label}: ${item.detail}`);
    }
    if (!item.iconClass.includes(`cm-completionIcon-${target.type}`)) {
      throw new Error(`Wrong icon class for ${target.label}: ${item.iconClass}`);
    }
    if (item.iconText !== target.iconText) {
      throw new Error(`Wrong icon text for ${target.label}: ${item.iconText}`);
    }
    if (!item.iconColor) throw new Error(`Missing icon color for ${target.label}`);
  }
  if (new Set(expected.map((target) => items.find((item) => item.label === target.label).iconColor)).size !== 3) {
    throw new Error('Expected distinct icon colors for notes, whiteboards, and attachments');
  }

  await send('Input.insertText', { text: 'ki' });
  await acceptCompletion('inbox/Kitchen');
  await expectLine('[[inbox/Kitchen]]');

  await newLineInput('![[sket');
  await acceptCompletion('attachments/sketch.png');
  await expectLine('![[attachments/sketch.png]]');

  await newLineInput('![[Plan');
  await acceptCompletion('inbox/Plan.excalidraw');
  await expectLine('![[inbox/Plan.excalidraw]]');

  await sleep(1800);
  await navigate(`${base}/notes`);
  await waitFor(
    () => evaluate(`Boolean(document.querySelector('button[data-sidebar-folder="inbox"]'))`),
    'sidebar folders'
  );
  const initiallyExpanded = await evaluate(
    `[...document.querySelectorAll('button[data-sidebar-folder]')].filter((el) => el.getAttribute('aria-expanded') === 'true').length`
  );
  if (initiallyExpanded !== 0) {
    throw new Error(`Expected folders collapsed by default, found ${initiallyExpanded} expanded`);
  }

  async function expandSidebarFolder(folder) {
    await waitFor(
      () =>
        evaluate(
          `Boolean(document.querySelector('button[data-sidebar-folder=${JSON.stringify(folder)}]'))`
        ),
      `sidebar folder ${folder}`
    );
    const state = await evaluate(`(() => {
      const button = document.querySelector('button[data-sidebar-folder=${JSON.stringify(folder)}]');
      if (!button) return 'missing';
      if (button.getAttribute('aria-expanded') === 'true') return 'already';
      button.click();
      return 'clicked';
    })()`);
    if (state === 'missing') throw new Error(`Sidebar folder missing: ${folder}`);
    await sleep(150);
  }

  async function openSidebarMenu(label) {
    const opened = await evaluate(`(() => {
      const button = document.querySelector('button[aria-label="Actions for ${label}"]');
      if (!button) return false;
      button.click();
      return true;
    })()`);
    if (!opened) throw new Error(`Sidebar actions button missing for ${label}`);
    await waitFor(
      () => evaluate(`document.querySelectorAll('[data-slot="dropdown-menu-item"]').length > 0`),
      `sidebar menu for ${label}`
    );
    await sleep(150);
  }

  async function clickSidebarMenuItem(label) {
    const clicked = await evaluate(`(() => {
      const item = [...document.querySelectorAll('[data-slot="dropdown-menu-item"]')]
        .filter((el) => el.getClientRects().length > 0)
        .find((el) => el.textContent.trim() === ${JSON.stringify(label)});
      if (!item) return false;
      item.click();
      return true;
    })()`);
    if (!clicked) throw new Error(`Sidebar menu item missing: ${label}`);
  }

  await expandSidebarFolder('inbox');
  await waitFor(
    () => evaluate(`Boolean(document.querySelector('button[aria-label="Actions for Kitchen.md"]'))`),
    'sidebar note actions'
  );
  await openSidebarMenu('Kitchen.md');
  await clickSidebarMenuItem('Archive');
  await waitFor(async () => {
    const archived = await evaluate(
      `fetch('/api/v1/notes/by-path?path=archive/inbox/Kitchen.md').then((response) => response.ok)`
    );
    return archived;
  }, 'archived Kitchen note');
  const archivedOldStatus = await evaluate(
    `fetch('/api/v1/notes/by-path?path=inbox/Kitchen.md').then((response) => response.status)`
  );
  if (archivedOldStatus !== 404) {
    throw new Error(`Archived note still at old path: status ${archivedOldStatus}`);
  }
  await expandSidebarFolder('archive');
  await expandSidebarFolder('archive/inbox');
  await waitFor(
    () =>
      evaluate(`Boolean(document.querySelector('a[href="/n/archive/inbox/Kitchen.md"]'))`),
    'archived note row in sidebar'
  );

  await waitFor(
    () =>
      evaluate(
        `Boolean(document.querySelector('button[aria-label="Actions for Plan.excalidraw"]'))`
      ),
    'sidebar whiteboard actions'
  );
  await openSidebarMenu('Plan.excalidraw');
  await screenshot('sidebar-whiteboard-menu.png');
  await clickSidebarMenuItem('Delete');
  await waitFor(
    () =>
      evaluate(
        `[...document.querySelectorAll('[data-slot="dialog-title"]')].some((el) => el.textContent.trim() === 'Delete whiteboard?')`
      ),
    'delete whiteboard dialog'
  );
  const deleteDialogTitle = await evaluate(
    `[...document.querySelectorAll('[data-slot="dialog-title"]')].map((el) => el.textContent.trim()).find((text) => text.startsWith('Delete ')) ?? ''`
  );
  if (deleteDialogTitle !== 'Delete whiteboard?') {
    throw new Error(`Unexpected delete dialog title: ${deleteDialogTitle}`);
  }
  await sleep(100);
  await screenshot('delete-whiteboard-dialog.png');
  const deleteConfirmed = await evaluate(`(() => {
    const dialog = [...document.querySelectorAll('[data-slot="dialog-content"]')].find((el) =>
      el.textContent.includes('Delete whiteboard?')
    );
    const button = dialog
      ? [...dialog.querySelectorAll('button')].find((el) => el.textContent.trim() === 'Delete whiteboard')
      : null;
    if (!button) return false;
    button.click();
    return true;
  })()`);
  if (!deleteConfirmed) throw new Error('Delete whiteboard confirmation button missing');
  await waitFor(async () => {
    const gone = await evaluate(
      `fetch('/api/v1/whiteboards').then((response) => response.json()).then((body) => !body.whiteboards.some((board) => board.path === 'inbox/Plan.excalidraw'))`
    );
    return gone;
  }, 'deleted whiteboard removed from list');
  await waitFor(
    () =>
      evaluate(
        `Boolean(document.querySelector('button[aria-label="Actions for Plan.excalidraw"]')) === false`
      ),
    'deleted whiteboard row removed'
  );

  await openSidebarMenu('Preview.md');
  await screenshot('sidebar-note-menu.png');
  const noteMenuItems = await evaluate(
    `[...document.querySelectorAll('[data-slot="dropdown-menu-item"]')].filter((el) => el.getClientRects().length > 0).map((el) => el.textContent.trim())`
  );
  for (const label of ['Rename', 'Archive', 'Delete']) {
    if (!noteMenuItems.includes(label)) {
      throw new Error(`Note menu missing ${label}: ${JSON.stringify(noteMenuItems)}`);
    }
  }
  await key('Escape', 'Escape', 27);
  await sleep(200);

  await expandSidebarFolder('attachments');
  await waitFor(
    () => evaluate(`Boolean(document.querySelector('button[aria-label="Actions for sketch.png"]'))`),
    'sidebar attachment actions'
  );
  await openSidebarMenu('sketch.png');
  await screenshot('sidebar-attachment-menu.png');
  const attachmentMenuItems = await evaluate(
    `[...document.querySelectorAll('[data-slot="dropdown-menu-item"]')].filter((el) => el.getClientRects().length > 0).map((el) => el.textContent.trim())`
  );
  if (!attachmentMenuItems.includes('Delete')) {
    throw new Error(`Attachment menu missing Delete: ${JSON.stringify(attachmentMenuItems)}`);
  }
  await clickSidebarMenuItem('Delete');
  await waitFor(
    () =>
      evaluate(
        `[...document.querySelectorAll('[data-slot="dialog-title"]')].some((el) => el.textContent.trim() === 'Delete attachment?')`
      ),
    'delete attachment dialog'
  );
  const attachmentDialogTitle = await evaluate(
    `[...document.querySelectorAll('[data-slot="dialog-title"]')].map((el) => el.textContent.trim()).find((text) => text.startsWith('Delete ')) ?? ''`
  );
  if (attachmentDialogTitle !== 'Delete attachment?') {
    throw new Error(`Unexpected attachment delete dialog title: ${attachmentDialogTitle}`);
  }
  await sleep(100);
  await screenshot('delete-attachment-dialog.png');
  const attachmentDeleteConfirmed = await evaluate(`(() => {
    const dialog = [...document.querySelectorAll('[data-slot="dialog-content"]')].find((el) =>
      el.textContent.includes('Delete attachment?')
    );
    const button = dialog
      ? [...dialog.querySelectorAll('button')].find((el) => el.textContent.trim() === 'Delete attachment')
      : null;
    if (!button) return false;
    button.click();
    return true;
  })()`);
  if (!attachmentDeleteConfirmed) throw new Error('Delete attachment confirmation button missing');
  await waitFor(async () => {
    const status = await evaluate(
      `fetch('/api/v1/attachments/attachments/sketch.png').then((response) => response.status)`
    );
    return status === 404;
  }, 'deleted attachment removed from vault');
  await waitFor(
    () => evaluate(`!document.querySelector('button[aria-label="Actions for sketch.png"]')`),
    'deleted attachment row removed'
  );
  await waitFor(async () => {
    const listed = await evaluate(
      `fetch('/api/v1/trash').then((response) => response.json()).then((body) => body.items.some((item) => item.original_path === 'attachments/sketch.png' && item.kind === 'file'))`
    );
    return listed;
  }, 'trashed attachment listed');

  await waitFor(
    () =>
      evaluate(`Boolean(document.querySelector('button[aria-label="Actions for projects"]'))`),
    'sidebar folder actions'
  );
  await openSidebarMenu('projects');
  await screenshot('sidebar-folder-menu.png');
  const folderMenuItems = await evaluate(
    `[...document.querySelectorAll('[data-slot="dropdown-menu-item"]')].filter((el) => el.getClientRects().length > 0).map((el) => el.textContent.trim())`
  );
  for (const label of ['Rename', 'Archive', 'Delete']) {
    if (!folderMenuItems.includes(label)) {
      throw new Error(`Folder menu missing ${label}: ${JSON.stringify(folderMenuItems)}`);
    }
  }
  await clickSidebarMenuItem('Delete');
  await waitFor(
    () =>
      evaluate(
        `[...document.querySelectorAll('[data-slot="dialog-title"]')].some((el) => el.textContent.trim() === 'Delete folder?')`
      ),
    'delete folder dialog'
  );
  const folderDeleteDialogTitle = await evaluate(
    `[...document.querySelectorAll('[data-slot="dialog-title"]')].map((el) => el.textContent.trim()).find((text) => text.startsWith('Delete ')) ?? ''`
  );
  if (folderDeleteDialogTitle !== 'Delete folder?') {
    throw new Error(`Unexpected folder delete dialog title: ${folderDeleteDialogTitle}`);
  }
  const folderDialogCopy = await evaluate(
    `[...document.querySelectorAll('[data-slot="dialog-content"]')].find((el) => el.textContent.includes('Delete folder?'))?.textContent ?? ''`
  );
  if (!folderDialogCopy.includes('and everything inside it')) {
    throw new Error(`Folder delete dialog copy missing contents warning: ${folderDialogCopy}`);
  }
  await sleep(100);
  await screenshot('delete-folder-dialog.png');
  const folderDeleteConfirmed = await evaluate(`(() => {
    const dialog = [...document.querySelectorAll('[data-slot="dialog-content"]')].find((el) =>
      el.textContent.includes('Delete folder?')
    );
    const button = dialog
      ? [...dialog.querySelectorAll('button')].find((el) => el.textContent.trim() === 'Delete folder')
      : null;
    if (!button) return false;
    button.click();
    return true;
  })()`);
  if (!folderDeleteConfirmed) throw new Error('Delete folder confirmation button missing');
  await waitFor(async () => {
    const status = await evaluate(`fetch('/api/v1/dirs/projects').then((response) => response.status)`);
    return status === 404;
  }, 'deleted folder removed from vault');
  await waitFor(
    () =>
      evaluate(`!document.querySelector('button[aria-label="Actions for projects"]')`),
    'deleted folder row removed'
  );
  await waitFor(async () => {
    const listed = await evaluate(
      `fetch('/api/v1/trash').then((response) => response.json()).then((body) => body.items.some((item) => item.original_path === 'projects' && item.kind === 'folder'))`
    );
    return listed;
  }, 'trashed folder listed');

  const trashLinkClicked = await evaluate(`(() => {
    const link = document.querySelector('a[href="/trash"]');
    if (!link) return false;
    link.click();
    return true;
  })()`);
  if (!trashLinkClicked) throw new Error('Sidebar Trash link missing');
  await waitFor(
    () => evaluate(`location.pathname === '/trash' && document.querySelector('h1')?.textContent?.trim() === 'Trash'`),
    'trash page'
  );
  await waitFor(
    () => evaluate(`Boolean(document.querySelector('button[aria-label="Restore projects"]'))`),
    'trash folder row'
  );
  await screenshot('trash-page.png');

  await evaluate(`document.querySelector('button[aria-label="Restore projects"]').click()`);
  await waitFor(
    () =>
      evaluate(
        `[...document.querySelectorAll('[data-slot="dialog-title"]')].some((el) => el.textContent.trim() === 'Restore from trash?')`
      ),
    'restore dialog'
  );
  const restorePrefill = await evaluate(`document.querySelector('#restore-path')?.value ?? ''`);
  if (restorePrefill !== 'projects') {
    throw new Error(`Restore path was not prefilled: ${restorePrefill}`);
  }
  await sleep(100);
  await screenshot('restore-dialog.png');
  const restoreSubmitted = await evaluate(`(() => {
    const dialog = [...document.querySelectorAll('[data-slot="dialog-content"]')].find((el) =>
      el.textContent.includes('Restore from trash?')
    );
    const button = dialog
      ? [...dialog.querySelectorAll('button')].find((el) => el.textContent.trim() === 'Restore')
      : null;
    if (!button) return false;
    button.click();
    return true;
  })()`);
  if (!restoreSubmitted) throw new Error('Restore confirmation button missing');
  await waitFor(async () => {
    const restored = await evaluate(
      `fetch('/api/v1/notes/by-path?path=projects/Brief.md').then((response) => response.ok)`
    );
    return restored;
  }, 'restored folder note indexed');
  await waitFor(
    () => evaluate(`!document.querySelector('button[aria-label="Restore projects"]')`),
    'restored folder row removed from trash'
  );

  await waitFor(
    () => evaluate(`Boolean(document.querySelector('button[aria-label="Restore attachments/sketch.png"]'))`),
    'trash attachment row'
  );
  await evaluate(
    `document.querySelector('button[aria-label="Restore attachments/sketch.png"]').click()`
  );
  await waitFor(
    () =>
      evaluate(
        `[...document.querySelectorAll('[data-slot="dialog-content"]')].some((el) => el.getClientRects().length > 0 && el.textContent.includes('Restore from trash?'))`
      ),
    'restore attachment dialog'
  );
  const attachmentRestorePrefill = await evaluate(`(() => {
    const dialog = [...document.querySelectorAll('[data-slot="dialog-content"]')].find((el) =>
      el.getClientRects().length > 0 && el.textContent.includes('Restore from trash?')
    );
    return dialog?.querySelector('#restore-path')?.value ?? '';
  })()`);
  if (attachmentRestorePrefill !== 'attachments/sketch.png') {
    throw new Error(`Attachment restore path was not prefilled: ${attachmentRestorePrefill}`);
  }
  const attachmentRestoreSubmitted = await evaluate(`(() => {
    const dialog = [...document.querySelectorAll('[data-slot="dialog-content"]')].find((el) =>
      el.getClientRects().length > 0 && el.textContent.includes('Restore from trash?')
    );
    const button = dialog
      ? [...dialog.querySelectorAll('button')].find((el) => el.textContent.trim() === 'Restore')
      : null;
    if (!button) return false;
    button.click();
    return true;
  })()`);
  if (!attachmentRestoreSubmitted) throw new Error('Restore attachment confirmation button missing');
  await waitFor(async () => {
    const listed = await evaluate(
      `fetch('/api/v1/attachments').then((response) => response.json()).then((body) => body.attachments.some((item) => item.path === 'attachments/sketch.png'))`
    );
    return listed;
  }, 'restored attachment reindexed');
  await waitFor(
    () => evaluate(`!document.querySelector('button[aria-label="Restore attachments/sketch.png"]')`),
    'restored attachment row removed from trash'
  );

  await waitFor(
    () => evaluate(`Boolean(document.querySelector('button[aria-label="Purge inbox/Plan.excalidraw"]'))`),
    'trash whiteboard row'
  );
  await evaluate(
    `document.querySelector('button[aria-label="Purge inbox/Plan.excalidraw"]').click()`
  );
  await waitFor(
    () =>
      evaluate(
        `[...document.querySelectorAll('[data-slot="dialog-title"]')].some((el) => el.textContent.trim() === 'Purge from trash?')`
      ),
    'purge dialog'
  );
  await sleep(100);
  await screenshot('purge-dialog.png');
  const purgeConfirmed = await evaluate(`(() => {
    const dialog = [...document.querySelectorAll('[data-slot="dialog-content"]')].find((el) =>
      el.textContent.includes('Purge from trash?')
    );
    const button = dialog
      ? [...dialog.querySelectorAll('button')].find((el) => el.textContent.trim() === 'Purge permanently')
      : null;
    if (!button) return false;
    button.click();
    return true;
  })()`);
  if (!purgeConfirmed) throw new Error('Purge confirmation button missing');
  await waitFor(async () => {
    const gone = await evaluate(
      `fetch('/api/v1/trash').then((response) => response.json()).then((body) => !body.items.some((item) => item.original_path === 'inbox/Plan.excalidraw'))`
    );
    return gone;
  }, 'purged whiteboard removed from trash');

  await navigate(`${base}/notes`);
  await expandSidebarFolder('projects');
  await waitFor(
    () => evaluate(`Boolean(document.querySelector('a[href="/n/projects/Brief.md"]'))`),
    'restored folder row in sidebar'
  );

  if (exceptions.length) {
    throw new Error(`Browser exceptions: ${exceptions.join('\n')}`);
  }

  console.log(
    JSON.stringify(
      {
        passed: true,
        palette: {
          shortcut: mac ? 'Meta-K' : 'Alt-K',
          placeholder: paletteCopy.placeholder,
          hit: paletteHit,
          navigatedTo: paletteNavigatedTo
        },
        items: items.map(({ label, detail, iconText, iconColor }) => ({
          label,
          detail,
          iconText,
          iconColor
        })),
        inserted: [
          '[[inbox/Kitchen]]',
          '![[attachments/sketch.png]]',
          '![[inbox/Plan.excalidraw]]'
        ],
        sidebar: {
          archived: 'archive/inbox/Kitchen.md',
          deleteDialogTitle,
          deletedWhiteboard: 'inbox/Plan.excalidraw',
          folderDeleteDialogTitle,
          deletedFolder: 'projects',
          deletedAttachment: 'attachments/sketch.png'
        },
        trash: {
          restoredFolder: 'projects',
          restoredAttachment: 'attachments/sketch.png',
          purgedWhiteboard: 'inbox/Plan.excalidraw'
        },
        screenshots: screenshotDir ? fs.readdirSync(screenshotDir).sort() : [],
        exceptions
      },
      null,
      2
    )
  );
} catch (error) {
  exitCode = 1;
  console.error(`Browser acceptance failed: ${error.message}`);
  if (serverOutput) {
    console.error('--- server output (tail) ---');
    console.error(serverOutput.slice(-2000));
  }
} finally {
  try {
    ws?.close();
  } catch {}
  await stopProcess(chromium);
  await stopProcess(server);
  await sleep(250);
  try {
    fs.rmSync(tempDir, { recursive: true, force: true, maxRetries: 10, retryDelay: 150 });
  } catch (error) {
    console.error(`Warning: could not remove temporary directory ${tempDir}: ${error.message}`);
  }
}

process.exitCode = exitCode;
