export function RegisterImportRepro(): void {
	__ts2goHost_registerCommand("ir", "Import a shared Pi session");
}

export function IrCommand(): void {
	const ref = __ts2goHost_commandArgs().trim();
	if (!ref) {
		__ts2goHost_notify("Usage: /ir <gist-id | gist-url | pi.dev/session URL | issue URL>", "error");
		return;
	}
	const index = ref.indexOf("github.com/");
	if (index < 0) {
		__ts2goHost_notify("unsupported reference: " + ref, "error");
		return;
	}
	const text = __ts2goHost_fetchText(ref);
	if (text.length === 0) {
		__ts2goHost_notify("could not fetch " + ref, "error");
		return;
	}
	const path = __ts2goHost_join(__ts2goHost_sessionDir(), __ts2goHost_basename(ref));
	__ts2goHost_writeFile(path, text);
	__ts2goHost_switchSessionAndSend(path, "notice", "imported " + ref, "true");
}
