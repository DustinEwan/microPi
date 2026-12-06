function countWords(text: string): number {
	let words = 0;
	let inWord = false;
	for (let i = 0; i < text.length; i = i + 1) {
		const c = text.charCodeAt(i);
		const space = c === 32 || (c >= 9 && c <= 13) || c === 160 || c === 0x2028 || c === 0x2029;
		if (!space && !inWord) {
			words = words + 1;
		}
		inWord = !space;
	}
	return words;
}

export function RegisterWordCount(): void {
	__ts2goHost_registerToolJSON("word_count", "Counts words in a text file", '{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}');
	__ts2goHost_registerCommand("words", "Count the words of a file");
}

export function WordsCommand(): void {
	const path = __ts2goHost_commandArgs().trim();
	if (!path) {
		__ts2goHost_notify("Usage: /words <file>", "warning");
		return;
	}
	const text = __ts2goHost_readFile(path);
	const start = __ts2goHost_performanceNow();
	const words = countWords(text);
	const elapsed = (__ts2goHost_performanceNow() - start).toString();
	__ts2goHost_notify(path + ": " + words.toString() + " words (" + elapsed + " ms)", "info");
}
