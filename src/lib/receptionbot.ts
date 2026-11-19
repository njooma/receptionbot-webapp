import { GenericComponentClient, type JsonValue } from '@viamrobotics/sdk';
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

/**
 * Marks a guest as checked in and returns the updated guest. Checking in again keeps the original
 * check-in time, so retrying is safe.
 */
export async function checkInGuest(guestId: number): Promise<EventGuest> {
	const client = await receptionbot();
	const result = (await client.doCommand({ command: 'check_in_guest', guest_id: guestId })) as {
		guest?: EventGuest;
	};
	if (!result.guest) {
		throw new Error(`check_in_guest returned no guest for id ${guestId}`);
	}
	return result.guest;
}

export interface GuestUpdate {
	name: string;
	email: string | null;
	/** Null clears it. */
	extra: Record<string, unknown> | null;
}

/** Replaces a guest's name, email, and extra details. Check-in state and event are unchanged. */
export async function updateGuest(guestId: number, update: GuestUpdate): Promise<EventGuest> {
	const client = await receptionbot();
	const result = (await client.doCommand({
		command: 'update_guest',
		guest_id: guestId,
		name: update.name,
		email: update.email,
		// Parsed from JSON text by the caller, so it's JSON-safe even though it's typed as unknown.
		extra: update.extra as JsonValue
	})) as { guest?: EventGuest };
	if (!result.guest) {
		throw new Error(`update_guest returned no guest for id ${guestId}`);
	}
	return result.guest;
}

export interface NewEventGuest {
	name: string;
	email: string | null;
}

export interface NewEvent {
	name: string;
	/** ISO 8601, e.g. from `Date.toISOString()`. */
	starts_at: string;
	/** Slack user ID. */
	contact: string;
	is_public: boolean;
	primary_color: string | null;
	/** Base64-encoded image bytes, at most 256 KB before encoding. */
	icon: string | null;
	guests: NewEventGuest[];
}

/** Creates an event and its guest list together; if anything is invalid, nothing is saved. */
export async function createEvent(
	event: NewEvent
): Promise<{ event: ReceptionEvent; guests: EventGuest[] }> {
	const client = await receptionbot();
	const result = (await client.doCommand({
		command: 'create_event',
		...event,
		// Interfaces lack the index signature doCommand's JSON type needs; spreading yields plain objects.
		guests: event.guests.map((guest) => ({ ...guest }))
	})) as { event?: ReceptionEvent; guests?: EventGuest[] };
	if (!result.event) {
		throw new Error('create_event returned no event');
	}
	return { event: result.event, guests: result.guests ?? [] };
}

export type EventUpdate = Omit<NewEvent, 'guests'>;

export interface GuestChanges {
	add: NewEventGuest[];
	removeIds: number[];
}

/**
 * Replaces an event's details and optionally adds and removes guests, all atomically: if anything
 * is invalid, nothing is saved. Returns the stored event and the newly added guests.
 */
export async function updateEvent(
	id: number,
	update: EventUpdate,
	guestChanges: GuestChanges = { add: [], removeIds: [] }
): Promise<{ event: ReceptionEvent; addedGuests: EventGuest[] }> {
	const client = await receptionbot();
	const result = (await client.doCommand({
		command: 'update_event',
		id,
		...update,
		// Interfaces lack the index signature doCommand's JSON type needs; spreading yields plain objects.
		add_guests: guestChanges.add.map((guest) => ({ ...guest })),
		remove_guest_ids: guestChanges.removeIds
	})) as { event?: ReceptionEvent; added_guests?: EventGuest[] };
	if (!result.event) {
		throw new Error(`update_event returned no event for id ${id}`);
	}
	return { event: result.event, addedGuests: result.added_guests ?? [] };
}
