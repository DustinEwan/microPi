// Native compile of .pi/extensions/prompt-url-widget.ts through ts2go.
// Regex, file and gh CLI work is delegated to the host bridge; the matching,
// widget lines and session name logic stay in TypeScript.
export function RegisterPromptUrlWidget(): void {
	__ts2goHost_onEvent("before_agent_start");
	__ts2goHost_onEvent("session_start");
	__ts2goHost_onEvent("session_switch");
}

export function BeforeAgentStart(): void {
	const prompt = __ts2goHost_promptCapture();
	update(prompt);
}

export function SessionStart(): void {
	update(__ts2goHost_currentUserText());
}

export function SessionSwitch(): void {
	update(__ts2goHost_currentUserText());
}

function update(text: string): void {
	const matchText = __ts2goHost_promptMatch(text);
	if (matchText === "") {
		__ts2goHost_setWidget("prompt-url", "");
		return;
	}
	const match = JSON.parse(matchText);
	const metaText = __ts2goHost_ghMetadata(match.kind, match.target, __ts2goHost_cwd());
	let title = match.target;
	let detail = "";
	if (metaText !== "") {
		const meta = JSON.parse(metaText);
		if (meta.title !== "") title = meta.title;
		if (meta.detail !== "") detail = meta.detail;
		if (meta.displayUrl !== "") title = meta.displayUrl;
	}
	const lines = title + "\n";
	__ts2goHost_setWidget("prompt-url", lines + detail + "\n" + title);
	const label = match.kind;
	const desired = label + ": " + title;
	const current = __ts2goHost_getSessionName();
	if (current === "" || current === match.target || current === desired) {
		__ts2goHost_setSessionName(desired);
	}
}
