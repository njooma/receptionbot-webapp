import { CameraClient, GenericServiceClient } from '@viamrobotics/sdk';
import { getMachine } from './machine';

/**
 * Name of the camera that captures the image.
 * Notably, this is not the webcam that is shown to the user.
 */
const BUFFER_RESOURCE_NAME = 'visitor-photo';

/**
 * Name of the resource that handles the reception queue.
 */
const QUEUE_RESOURCE_NAME = 'reception-queue';

async function portraitCam(): Promise<CameraClient> {
	return new CameraClient(await getMachine(), BUFFER_RESOURCE_NAME);
}

async function queueBot(): Promise<GenericServiceClient> {
	return new GenericServiceClient(await getMachine(), QUEUE_RESOURCE_NAME);
}

export async function capturePhoto(): Promise<void> {
	const client = await portraitCam();
	await client.doCommand({ capture: {} });
}

export async function latestImage(): Promise<Uint8Array> {
	const client = await portraitCam();
	const images = await client.getImages();
	return images.images[0].image;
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
 * Queue a portrait of the photo currently held by the queue's `photo` camera (`visitor-photo`),
 * so call `capturePhoto` first. The queue turns the photo into strokes, keeps only those, and
 * clears the photo off the camera even if it's rejected. `name` is optional and just labels the job.
 */
export async function enqueuePortrait(name?: string): Promise<QueuedJob> {
	const client = await queueBot();
	const trimmed = name?.trim();
	return (await client.doCommand({
		enqueue_portrait: trimmed ? { name: trimmed } : {}
	})) as unknown as QueuedJob;
}

/** A job as summarised by the queue's `status` command. */
export interface JobSummary {
	job_id: string;
	kind: 'portrait' | 'name_tag';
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
}

export async function queueStatus(): Promise<QueueStatus> {
	const client = await queueBot();
	return (await client.doCommand({ status: {} })) as unknown as QueueStatus;
}
