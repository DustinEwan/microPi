// Native compile of .pi/extensions/import-repro.ts through ts2go.
// Parsing, gist fetch and session rewrite are delegated to the host bridge;
// command flow and user messages stay in TypeScript.
export function RegisterImportRepro(): void {
	__ts2goHost_registerCommand("IR", "Import a CI issue-analysis session from a gist ID, share URL, or issue URL and switch to it");
	__ts2goHost_onEvent("IR");
}

export function IR(): void {
	const ref = __ts2goHost_commandArgs();
	if (ref === "") {
		__ts2goHost_notify("Usage: /IR <gist-id | gist-url | pi.dev/session URL | issue URL>", "error");
		return;
	}
	try {
		const cwd = __ts2goHost_cwd();
		const parsedText = __ts2goHost_parseRef(ref, cwd);
		if (parsedText === "") {
			__ts2goHost_notify("IR: unsupported reference: " + ref, "error");
			return;
		}
		__ts2goHost_notify("Importing repro session from " + ref + "...", "info");
		const session = __ts2goHost_fetchGistSession(parsedText);
		if (session === "") {
			__ts2goHost_notify("IR: no session data found", "error");
			return;
		}
		const data = JSON.parse(session);
		const rewritten = __ts2goHost_rewriteSessionCwd(data.jsonl, data.cwd, cwd);
		const destination = __ts2goHost_join(__ts2goHost_sessionDir(), data.name);
		if (__ts2goHost_fileExists(destination)) {
			const overwrite = __ts2goHost_confirm(
				"Session already imported",
				"Overwrite " + destination + "? Local changes to that session will be lost.",
			);
			if (!overwrite) {
				__ts2goHost_notify("Import cancelled", "warning");
				return;
			}
		}
		__ts2goHost_writeFile(destination, rewritten);
		__ts2goHost_notify(
			"Imported session " + data.id + " (cwd " + data.cwd + " -> " + cwd + ")",
			"info",
		);
		__ts2goHost_sendNoticeToSession(destination, data.notice, data.cwd, cwd);
	} catch {
		__ts2goHost_notify("IR: import failed", "error");
	}
}
