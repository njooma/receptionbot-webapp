import {
	getManualMode,
	isGripperClosed,
	queueStatus,
	type PaperWait,
	type QueuePause,
	type QueueStatus
} from './drawbot';

/** Delay between queue refreshes while polling. */
const POLL_INTERVAL_MS = 1000;

export type Control = 'pause' | 'resume' | 'home' | 'manual' | 'gripper' | 'cancel';

/**
 * The queue's status, shared by everything that shows or controls it (the pause banner and the
 * info modal), so they agree and the machine is only polled once.
 */
export const queue = $state<{
	status?: QueueStatus;
	error?: string;
	/** The arm's manual mode, read only while paused; undefined when unknown. */
	manualMode?: boolean;
	/** Whether the gripper is closed, read only while paused; undefined when unknown. */
	gripperClosed?: boolean;
	/** The control whose request is in flight, so its button can show it. */
	busy?: Control;
	controlError?: string;
}>({});

export async function refreshQueue(): Promise<void> {
	try {
		queue.status = await queueStatus();
		queue.error = undefined;
	} catch (err) {
		queue.error = `Couldn't load: ${(err as Error).message}`;
	}
	if (!queue.status?.paused) {
		queue.manualMode = undefined;
		queue.gripperClosed = undefined;
		return;
	}
	const [manualMode, gripperClosed] = await Promise.allSettled([
		getManualMode(),
		isGripperClosed()
	]);
	queue.manualMode = manualMode.status === 'fulfilled' ? manualMode.value : undefined;
	queue.gripperClosed = gripperClosed.status === 'fulfilled' ? gripperClosed.value : undefined;
}

/** Run a control's request, showing it as busy, then refresh so the result shows at once. */
export async function runControl(name: Control, action: () => Promise<unknown>): Promise<void> {
	queue.busy = name;
	queue.controlError = undefined;
	try {
		await action();
	} catch (err) {
		queue.controlError = (err as Error).message;
	} finally {
		queue.busy = undefined;
	}
	await refreshQueue();
}

/** Keep the queue fresh until the returned function is called. */
export function pollQueue(): () => void {
	// Wait for each refresh to finish before scheduling the next, so slow
	// responses can't pile up or land out of order.
	let stopped = false;
	let timeout: ReturnType<typeof setTimeout>;
	const poll = async () => {
		await refreshQueue();
		if (!stopped) timeout = setTimeout(poll, POLL_INTERVAL_MS);
	};
	void poll();
	return () => {
		stopped = true;
		clearTimeout(timeout);
	};
}

/** What paused the queue, and what to do about it. */
export function describePause(pause: QueuePause): string {
	const since = formatTime(pause.since);
	switch (pause.reason) {
		case 'operator':
		case undefined:
			return `Paused by staff since ${since}.`;
		case 'excess_force':
			return `Stopped at ${since}: the pen touched down too early, so the cap is probably still on. Take it off, then resume.`;
		case 'pressing_too_hard':
			return `Stopped at ${since}: the pen pressed too hard on the paper. Check the sheet is lying flat and the paper height is right, then resume.`;
		default:
			return `Stopped at ${since}: ${pause.error ?? pause.reason}. Fix it, then resume.`;
	}
}

function formatTime(rfc3339: string): string {
	return new Intl.DateTimeFormat(undefined, { timeStyle: 'medium' }).format(Date.parse(rfc3339));
}

export function describePaperWait(wait: PaperWait): string {
	const sheets = wait.kind === 'card' ? 'portrait cards' : 'name tags';
	if (wait.error) {
		return `Couldn't look for ${sheets}: ${wait.error}. More paper won't fix this; check the paper finder, then resume.`;
	}
	return `Out of ${sheets} since ${formatTime(wait.since)}. Put more down, then resume.`;
}
