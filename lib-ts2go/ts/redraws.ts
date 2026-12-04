// Native compile of .pi/extensions/redraws.ts through ts2go.


export function RegisterRedraws(): void {
	__ts2goHost_registerCommand("TUI", "Show TUI stats");
	__ts2goHost_onEvent("TUI");
}

export function TUI(): void {
	if (__ts2goHost_customTui() < 0) return;
	__ts2goHost_notify("TUI full redraws: " + String(__ts2goHost_customTui()), "info");
}
