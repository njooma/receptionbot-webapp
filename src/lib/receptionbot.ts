import { GenericComponentClient, GenericServiceClient } from '@viamrobotics/sdk';
import type {
	EventForView,
	GetV1CalendarsEventsListData,
	GetV1EventsGuestsListData,
	Guest
} from './luma';
import { getMachine } from './machine';

/**
 * Name of the `njooma:receptionbot-web:webapp` component in the machine config.
 * Slack calls go through its DoCommand so the bot token stays on the machine.
 */
const RESOURCE_NAME = 'webapp';

/**
 * Name of the `njooma:receptionbot-web:luma` service in the machine config.
 * Luma calls go through its DoCommand so the API key stays on the machine.
 */
const LUMA_RESOURCE_NAME = 'luma';

/** Query parameters for Luma's list-events endpoint; mirrors Go's `GetV1CalendarsEventsListParams`. */
export type ListEventsParams = NonNullable<GetV1CalendarsEventsListData['query']>;

/** An event as returned by the luma service */
export type LumaEvent = EventForView;

/** Query parameters for Luma's list-guests endpoint; mirrors Go's `GetV1EventsGuestsListParams`. */
export type ListEventsGuestsParams = NonNullable<GetV1EventsGuestsListData['query']>;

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
	/** Base64-encoded image bytes; render with a `data:` URL. */
	icon: string | null;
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

async function lumaClient(): Promise<GenericServiceClient> {
	return new GenericServiceClient(await getMachine(), LUMA_RESOURCE_NAME);
}

/**
 * List all the events stored in the database.
 */
export async function listEvents(): Promise<ReceptionEvent[]> {
	const client = await receptionbot();
	const result = (await client.doCommand({ command: 'list_events' })) as {
		events?: ReceptionEvent[];
	};
	return result.events ?? [];
}

/**
 * Lists events from Luma via the luma service. `params` are sent as top-level keys alongside
 * `command`, using the same snake_case names as the Luma API (`after`, `before`, ...).
 */
export async function listEventsNew(params: ListEventsParams = {}): Promise<LumaEvent[]> {
	const client = await lumaClient();
	const result = (await client.doCommand({ command: 'list_events', params })) as {
		events?: LumaEvent[];
	};
	return result.events ?? [];
}

/** Lists Luma events starting today, midnight to midnight in the browser's timezone. */
export async function listTodaysEventsNew(): Promise<LumaEvent[]> {
	const timeZone = Temporal.Now.timeZoneId();
	// Midnight today in the browser's timezone; ZonedDateTime handles DST, so `tomorrow` is midnight too.
	const today = Temporal.Now.plainDateISO(timeZone).toZonedDateTime(timeZone);
	const tomorrow = today.add({ days: 1 });
	return await listEventsNew({
		after: today.toInstant().toString(),
		before: tomorrow.toInstant().toString()
	});
}

export async function getEventNew(eventId: string): Promise<LumaEvent> {
	const client = await lumaClient();
	const result = (await client.doCommand({ command: 'get_event', event_id: eventId })) as {
		event: LumaEvent;
	};
	return result.event;
}

export async function listGuests(eventId: string): Promise<Guest[]> {
	const client = await lumaClient();
	const result = (await client.doCommand({ command: 'list_guests', event_id: eventId })) as {
		guests?: Guest[];
	};
	return result.guests ?? [];
}
