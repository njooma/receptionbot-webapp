import { GenericComponentClient } from '@viamrobotics/sdk';
import { getMachine } from './machine';

/**
 * Name of the `njooma:receptionbot-web:webapp` component in the machine config.
 * Slack calls go through its DoCommand so the bot token stays on the machine.
 */
const RESOURCE_NAME = 'webapp';

export interface SlackUser {
	id: string;
	name: string;
	real_name: string;
	display_name: string;
	image: string;
}

/** Timestamps are UTC ISO 8601 strings, e.g. `2026-11-14T18:30:00Z`. */
export interface ReceptionEvent {
	id: number;
	name: string;
	starts_at: string;
	/** Slack user ID of the event's point of contact. */
	contact: string;
	is_public: boolean;
	/** `#rrggbb`, lowercase. */
	primary_color: string | null;
	created_at: string;
	modified_at: string;
}

export interface EventGuest {
	id: number;
	event_id: number;
	name: string;
	email: string | null;
	/** Event-specific details, e.g. t-shirt size or dietary restrictions. */
	extra: Record<string, unknown> | null;
	/** Null until the guest checks in. */
	checked_in_at: string | null;
	created_at: string;
	modified_at: string;
}

async function receptionbot(): Promise<GenericComponentClient> {
	return new GenericComponentClient(await getMachine(), RESOURCE_NAME);
}

export async function listSlackUsers(): Promise<SlackUser[]> {
	const client = await receptionbot();
	const result = (await client.doCommand({ command: 'list_slack_users' })) as {
		users?: SlackUser[];
	};
	return result.users ?? [];
}

export async function notifyHost(hostId: string, guestName: string): Promise<void> {
	const client = await receptionbot();
	await client.doCommand({ command: 'notify_host', host_id: hostId, guest_name: guestName });
}

/**
 * Lists events starting today in the browser's timezone, ordered by start time.
 * Pass `isPublic` to only return public (`true`) or private (`false`) events.
 */
export async function listTodaysEvents(
	options: { isPublic?: boolean } = {}
): Promise<ReceptionEvent[]> {
	const client = await receptionbot();
	const result = (await client.doCommand({
		command: 'list_todays_events',
		timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
		...(options.isPublic === undefined ? {} : { is_public: options.isPublic })
	})) as { events?: ReceptionEvent[] };
	return result.events ?? [];
}

/** Fetches a single event; rejects if no event has that ID. */
export async function getEvent(id: number): Promise<ReceptionEvent> {
	const client = await receptionbot();
	const result = (await client.doCommand({ command: 'get_event', id })) as {
		event?: ReceptionEvent;
	};
	if (!result.event) {
		throw new Error(`get_event returned no event for id ${id}`);
	}
	return result.event;
}

/** Lists the guests registered for an event, ordered by name; rejects if no event has that ID. */
export async function getEventGuests(eventId: number): Promise<EventGuest[]> {
	const client = await receptionbot();
	const result = (await client.doCommand({ command: 'get_event_guests', event_id: eventId })) as {
		guests?: EventGuest[];
	};
	return result.guests ?? [];
}
