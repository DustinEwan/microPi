// Native compile of .pi/extensions/tps.ts through ts2go.
export function RegisterTps(): void {
	__ts2goHost_onEvent("agent_start");
	__ts2goHost_onEvent("agent_end");
}

export function AgentEnd(): void {
	const elapsed = __ts2goHost_agentElapsedMs();
	if (elapsed <= 0) return;
	const usage = JSON.parse(__ts2goHost_agentUsage());
	const output = usage.output;
	if (output <= 0) return;
	const seconds = elapsed / 1000;
	const tps = Math.round((output / seconds) * 10) / 10;
	const roundedSeconds = Math.round(seconds * 10) / 10;
	__ts2goHost_notify(
		"TPS " + String(tps) + " tok/s. out " + String(output) + ", in " + String(usage.input) +
		", cache r/w " + String(usage.cacheRead) + "/" + String(usage.cacheWrite) +
		", total " + String(usage.totalTokens) + ", " + String(roundedSeconds) + "s",
		"info",
	);
}
