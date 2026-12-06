export function RegisterTps(): void {
	__ts2goHost_onEvent("agent_start");
	__ts2goHost_onEvent("agent_end");
}

export function AgentStart(): void {
	const start = __ts2goHost_now();
	__ts2goHost_setSessionName(__ts2goHost_getSessionName());
	__ts2goHost_notify("agent start: " + start.toString(), "debug");
}

export function AgentEnd(): void {
	if (!__ts2goHost_hasUI()) return;
	const elapsed = __ts2goHost_agentElapsedMs();
	if (elapsed <= 0) return;
	const usage = __ts2goHost_agentUsage();
	__ts2goHost_notify("TPS " + usage + " in " + elapsed.toString() + "ms", "info");
}
