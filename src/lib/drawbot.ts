import { ArmClient, GenericServiceClient, GripperClient } from '@viamrobotics/sdk';
import { getMachine } from './machine';

/**
 * Name of the resource that handles the reception queue.
 */
const QUEUE_RESOURCE_NAME = 'reception-queue';

/** Name of the arm the queue draws with; manual mode is set on it directly. */
const ARM_RESOURCE_NAME = 'arm';

/** Name of the gripper that holds the pen. */
const GRIPPER_RESOURCE_NAME = 'gripper';

async function queueBot(): Promise<GenericServiceClient> {
	return new GenericServiceClient(await getMachine(), QUEUE_RESOURCE_NAME);
}

/** Base64 of a blob's bytes, without the `data:` URL prefix. */
function toBase64(blob: Blob): Promise<string> {
	return new Promise((resolve, reject) => {
		const reader = new FileReader();
		reader.onload = () => resolve((reader.result as string).split(',', 2)[1]);
		reader.onerror = () => reject(reader.error ?? new Error("Couldn't read the photo."));
		reader.readAsDataURL(blob);
	});
}

/** Returned by the queue for a newly added job. */
export interface QueuedJob {
	job_id: string;
	/** Place in line; name tags always go ahead of portraits. */
	position: number;
}

export async function enqueueNameTag(name: string): Promise<QueuedJob> {
	const client = await queueBot();
	return (await client.doCommand({
		enqueue_name_tag: { name: name.trim() }
	})) as unknown as QueuedJob;
}

/**
 * Queue a portrait of `photo`, a still taken with this device's own camera. The queue turns the
 * photo into strokes and keeps only those. `name` is optional and just labels the job.
 */
export async function enqueuePortrait(photo: Blob, name?: string): Promise<QueuedJob> {
	const client = await queueBot();
	const trimmed = name?.trim();
	return (await client.doCommand({
		enqueue_portrait: { image_b64: await toBase64(photo), ...(trimmed && { name: trimmed }) }
	})) as unknown as QueuedJob;
}

/** A job as summarised by the queue's `status` command. */
export interface JobSummary {
	job_id: string;
	kind: 'portrait' | 'name_tag' | 'text';
	name?: string;
	state: 'queued' | 'active' | 'paused' | 'done' | 'failed' | 'canceled';
	created_at: string;
	finished_at?: string;
	error?: string;
	/** Portraits only: how many strokes are drawn so far, out of the total. */
	polylines_done?: number;
	polylines_total?: number;
}

export interface QueueStatus {
	/** The job being drawn right now, if any. */
	active: JobSummary | null;
	/** Jobs still to draw, in the order they'll run. */
	waiting: JobSummary[];
	finished: JobSummary[];
	/** Only present while the queue is paused; nothing starts until `resumeQueue`. */
	paused?: QueuePause;
	/**
	 * Only present while jobs are waiting for a blank sheet, which happens only when the queue
	 * has a `paper_finder`. Those jobs stay put until `resumeQueue` is called.
	 */
	needs_paper?: PaperWait[];
}

export interface QueuePause {
	/** When the queue was paused (RFC 3339). */
	since: string;
	/**
	 * Why: `operator` for a `pauseQueue`; otherwise the drawer's force guard stopped a job and the
	 * queue paused itself. `excess_force` means the pen met the paper too early, which is what a cap
	 * left on looks like; `pressing_too_hard` means too much force with the pen on the paper. The
	 * job it stopped goes first (or resumes) on `resumeQueue`. Absent from queues that predate it.
	 */
	reason?: 'operator' | 'excess_force' | 'pressing_too_hard' | (string & {});
	/** The drawer's own message for a force-guard pause, which says what to fix. */
	error?: string;
}

/**
 * A kind of sheet the queue's paper finder couldn't find. Note the naming: `card` is the sheet
 * portraits are drawn on, `name_tag` the one name tag and text jobs are written on.
 */
export interface PaperWait {
	kind: 'card' | 'name_tag';
	/** When the queue started waiting (RFC 3339); restarts on each `resumeQueue`. */
	since: string;
	/**
	 * Set when the finder itself failed (e.g. it isn't calibrated) rather than just finding no
	 * blank sheet; putting paper down won't fix that.
	 */
	error?: string;
}

export async function queueStatus(): Promise<QueueStatus> {
	const client = await queueBot();
	return (await client.doCommand({ status: {} })) as unknown as QueueStatus;
}

/**
 * Drop one job for good. A job that's drawing is stopped where it is and its sheet is left as it
 * is; the queue moves on to the next job. Fails if the job is already done, failed or canceled.
 */
export async function cancelJob(jobId: string): Promise<JobSummary> {
	const client = await queueBot();
	return (await client.doCommand({ cancel_job: { job_id: jobId } })) as unknown as JobSummary;
}

/**
 * Stop the arm immediately, mid-stroke or mid-letter, and hold every job. An interrupted name tag
 * goes back to the front of the queue; an interrupted portrait resumes from the stroke it was on.
 */
export async function pauseQueue(): Promise<QueueStatus> {
	const client = await queueBot();
	return (await client.doCommand({ pause: {} })) as unknown as QueueStatus;
}

/**
 * Lift a pause, and let jobs waiting for a blank sheet look again. If there's still no sheet,
 * `needs_paper` comes back once the queue has looked.
 */
export async function resumeQueue(): Promise<QueueStatus> {
	const client = await queueBot();
	return (await client.doCommand({ resume: {} })) as unknown as QueueStatus;
}

/** Send the arm to its rest pose. The queue refuses unless it's paused. */
export async function goHome(): Promise<void> {
	const client = await queueBot();
	await client.doCommand({ go_home: {} });
}

/** Whether the arm is in manual mode, where it can be moved by hand. */
export async function getManualMode(): Promise<boolean> {
	return new ArmClient(await getMachine(), ARM_RESOURCE_NAME).getManualMode();
}

/** Enter or leave manual mode. The arm refuses to enter it while it's moving. */
export async function setManualMode(on: boolean): Promise<void> {
	await new ArmClient(await getMachine(), ARM_RESOURCE_NAME).setManualMode(on);
}

async function gripper(): Promise<GripperClient> {
	return new GripperClient(await getMachine(), GRIPPER_RESOURCE_NAME);
}

/**
 * Whether the gripper is closed. The gripper API can't report its jaw position directly, so
 * this treats "holding something" (the pen) as closed and anything else as open.
 */
export async function isGripperClosed(): Promise<boolean> {
	return (await gripper()).isHoldingSomething();
}

/** Open the gripper, releasing whatever it's holding, e.g. to swap the pen. */
export async function openGripper(): Promise<void> {
	await (await gripper()).open();
}

/** Close the gripper, e.g. on a freshly inserted pen. */
export async function closeGripper(): Promise<void> {
	await (await gripper()).grab();
}
