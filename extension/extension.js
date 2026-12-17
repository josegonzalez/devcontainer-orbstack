'use strict';

const { execFile } = require('child_process');
const fs = require('fs');
const os = require('os');
const path = require('path');
const vscode = require('vscode');
const lib = require('./lib');

const MUTATOR = { applyAtProcessCreation: true, applyAtShellIntegration: true };

/**
 * Activates on startup ("*") so the PATH change below lands before other
 * extensions start language servers. Every extension in the local extension
 * host shares this process's environment, so processes they spawn afterwards
 * find the shims first.
 */
function activate(context) {
  const root = lib.cacheRoot(process.env, os.homedir());
  const folders = () => lib.localFolders(vscode.workspace.workspaceFolders);
  const found = lib.findMachine(root, folders());
  const isolated = Boolean(found) && lib.isIsolated(root, found.workspace);

  const status = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Left, 100);
  context.subscriptions.push(status);

  const env = context.environmentVariableCollection;
  env.clear();
  if (found) {
    process.env.PATH = lib.prependPath(found.bin, process.env.PATH);
    process.env.DCO_SHIMS = found.bin;
    env.prepend('PATH', found.bin + path.delimiter, MUTATOR);
    env.replace('DCO_SHIMS', found.bin, MUTATOR);
    env.description = `Commands run in OrbStack machine ${found.machine}`;
    status.text = isolated ? `$(shield) ${found.machine} (isolated)` : `$(vm) ${found.machine}`;
    status.tooltip = isolated
      ? `Commands run in isolated OrbStack machine ${found.machine}. Extensions still run on macOS; open the repo over Remote-SSH to run them in the machine.`
      : `Terminals, tasks and language servers run in OrbStack machine ${found.machine}`;
    status.command = 'devcontainerOrbstack.shell';
    status.show();
  } else if (lib.findUnsetFolder(folders())) {
    status.text = '$(vm) Start OrbStack machine';
    status.tooltip = 'This repo has an OrbStack config but no machine yet';
    status.command = 'devcontainerOrbstack.up';
    status.show();
  }

  const runInTerminal = (name, args) => {
    const cwd = (found && found.folder) || folders()[0];
    const term = vscode.window.createTerminal({ name, cwd });
    term.show();
    term.sendText(['devcontainer-orbstack', ...args].join(' '));
  };
  // The default terminal may be a shell in the machine, which doesn't have
  // devcontainer-orbstack, so these commands name a macOS shell.
  const runOnMac = (name, args) => {
    if (!found) {
      vscode.window.showInformationMessage('This window has no OrbStack machine. Open the repo from your Mac and start one first.');
      return;
    }
    const term = vscode.window.createTerminal({
      name,
      cwd: found.workspace,
      shellPath: process.env.SHELL || '/bin/zsh',
      shellArgs: ['-l'],
    });
    term.show();
    term.sendText(['devcontainer-orbstack', ...args, '--workspace', lib.quote(found.workspace)].join(' '));
  };
  const switchMode = async () => {
    const choice = !found || (await vscode.window.showWarningMessage(
      isolated
        ? `Rebuild ${found.machine} as a normal machine that can see your home folder?`
        : `Rebuild ${found.machine} as an isolated machine that only sees this repo?`,
      { modal: true, detail: 'This deletes the machine and everything in it outside the repo, then creates it from scratch.' },
      'Rebuild',
    ));
    if (choice) {
      runOnMac('devcontainer-orbstack rebuild', ['rebuild', `--isolated=${!isolated}`]);
    }
  };
  const openRemote = () => {
    const editor = lib.editorName(vscode.env.uriScheme);
    runOnMac('devcontainer-orbstack open', ['open', '--remote', ...(editor ? ['--editor', editor] : [])]);
  };
  context.subscriptions.push(
    vscode.commands.registerCommand('devcontainerOrbstack.up', () => runInTerminal('devcontainer-orbstack up', ['up'])),
    vscode.commands.registerCommand('devcontainerOrbstack.shell', () => {
      vscode.window.createTerminal(machineProfile(found).options).show();
    }),
    vscode.commands.registerCommand('devcontainerOrbstack.switchMode', switchMode),
    vscode.commands.registerCommand('devcontainerOrbstack.openRemote', openRemote),
    vscode.commands.registerCommand('devcontainerOrbstack.useMachineTerminal', () => setDefaultTerminal()),
    vscode.window.registerTerminalProfileProvider(PROFILE_ID, {
      provideTerminalProfile: () => machineProfile(found),
    }),
  );

  if (found) {
    offerDefaultTerminal(context);
    hideReopenPrompt(context, found);
  }
  watchIndex(context, root, folders, found);
}

const PROFILE_ID = 'devcontainerOrbstack.machine';
const PROFILE_TITLE = 'OrbStack machine';
const DEFAULT_PROFILE_SETTING = 'defaultProfile.osx';

/**
 * Returns the terminal profile: a login shell in the machine, in the folder
 * the terminal opens in, via the generated orb-sh. Windows without a machine
 * get the user's normal login shell.
 */
function machineProfile(found) {
  if (found) {
    return new vscode.TerminalProfile({
      name: found.machine,
      shellPath: path.join(found.bin, 'orb-sh'),
      cwd: found.folder,
      iconPath: new vscode.ThemeIcon('vm'),
    });
  }
  if (vscode.env.remoteName) {
    // This Mac's shell may not exist there, so use the window's default.
    return new vscode.TerminalProfile({});
  }
  return new vscode.TerminalProfile({
    shellPath: process.env.SHELL || '/bin/zsh',
    shellArgs: ['-l'],
  });
}

function isDefaultTerminal() {
  return vscode.workspace.getConfiguration('terminal.integrated').get(DEFAULT_PROFILE_SETTING) === PROFILE_TITLE;
}

async function setDefaultTerminal() {
  await vscode.workspace
    .getConfiguration('terminal.integrated')
    .update(DEFAULT_PROFILE_SETTING, PROFILE_TITLE, vscode.ConfigurationTarget.Global);
  vscode.window.showInformationMessage(
    'New terminals now open in the OrbStack machine in repos that have one, and your normal shell everywhere else.',
  );
}

const REOPEN_SECTION = 'dev.containers';
const REOPEN_KEY = 'showReopenInContainerPrompt';

function isGitIgnored(cwd, file) {
  return new Promise((resolve) => {
    execFile('git', ['check-ignore', '-q', file], { cwd }, (err) => resolve(!err));
  });
}

/**
 * Turns off the Dev Containers "Reopen in Container" prompt for this repo,
 * which otherwise offers the repo's Docker devcontainer.json. The setting is
 * written to the folder's .vscode/settings.json: silently when git ignores
 * that file, after asking once when it doesn't.
 */
async function hideReopenPrompt(context, found) {
  const folder = (vscode.workspace.workspaceFolders || []).find((f) => f.uri.fsPath === found.folder);
  if (!folder) {
    return;
  }
  const config = vscode.workspace.getConfiguration(REOPEN_SECTION, folder.uri);
  const current = config.inspect(REOPEN_KEY);
  if (current && current.workspaceFolderValue === false) {
    return;
  }
  const write = () => config.update(REOPEN_KEY, false, vscode.ConfigurationTarget.WorkspaceFolder);
  const settingsFile = path.join('.vscode', 'settings.json');
  if (await isGitIgnored(found.folder, settingsFile)) {
    await write();
    return;
  }
  const key = `askedHideReopenPrompt:${found.folder}`;
  if (context.globalState.get(key)) {
    return;
  }
  context.globalState.update(key, true);
  const choice = await vscode.window.showInformationMessage(
    `Hide the "Reopen in Container" prompt in this repo while it uses OrbStack machine ${found.machine}? ` +
      'This adds a setting to .vscode/settings.json, which git tracks here.',
    'Hide prompt',
    'Not now',
  );
  if (choice === 'Hide prompt') {
    await write();
  }
}

/** Asks once whether new terminals should open in the machine by default. */
function offerDefaultTerminal(context) {
  const key = 'offeredDefaultTerminal';
  if (isDefaultTerminal() || context.globalState.get(key)) {
    return;
  }
  context.globalState.update(key, true);
  vscode.window
    .showInformationMessage(
      'Open new terminals inside the OrbStack machine by default? Repos without a machine keep your normal shell.',
      'Yes',
      'No',
    )
    .then((choice) => {
      if (choice === 'Yes') {
        setDefaultTerminal();
      }
    });
}

/** Offers a reload when this window's machine appears or changes. */
function watchIndex(context, root, folders, found) {
  let prompted = false;
  const check = () => {
    const now = lib.findMachine(root, folders());
    const before = found ? found.machine : null;
    const after = now ? now.machine : null;
    if (prompted || before === after) {
      return;
    }
    prompted = true;
    const message = after
      ? `OrbStack machine ${after} is ready. Reload the window to run commands in it.`
      : 'The OrbStack machine for this window was removed. Reload the window to stop using it.';
    vscode.window.showInformationMessage(message, 'Reload Window').then((choice) => {
      prompted = false;
      if (choice === 'Reload Window') {
        vscode.commands.executeCommand('workbench.action.reloadWindow');
      }
    });
  };
  try {
    fs.mkdirSync(root, { recursive: true });
    const watcher = fs.watch(root, (_event, file) => {
      if (!file || file === 'index.json') {
        check();
      }
    });
    context.subscriptions.push({ dispose: () => watcher.close() });
  } catch (_) {
    // Watching is a convenience; without it a manual reload still works.
  }
}

function deactivate() {}

module.exports = { activate, deactivate };
