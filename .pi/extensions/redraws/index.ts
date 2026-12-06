export function RegisterRedraws(): void {
	__ts2goHost_registerCommand("tui", "Show TUI stats");
}

export function TuiCommand(): void {
	if (!__ts2goHost_hasUI()) return;
	__ts2goHost_notify("TUI full redraws are only available in the Node build", "info");
}
