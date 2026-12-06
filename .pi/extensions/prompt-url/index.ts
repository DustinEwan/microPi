export function RegisterPromptUrl(): void {
	__ts2goHost_onEvent("before_agent_start");
	__ts2goHost_onEvent("session_switch");
	__ts2goHost_onEvent("session_start");
}

export function BeforeAgentStart(): void {
	if (!__ts2goHost_hasUI()) return;
	const prompt = __ts2goHost_promptCapture();
	const index = prompt.indexOf("github.com/");
	if (index < 0) return;
	__ts2goHost_setSessionName("pr:" + prompt.substring(index + 11, index + 19));
}

export function SessionSwitch(): void {
	const name = __ts2goHost_getSessionName();
	if (name.length > 0) __ts2goHost_notify("session: " + name, "info");
}

export function SessionStart(): void {
	__ts2goHost_notify("cwd: " + __ts2goHost_cwd(), "info");
}
