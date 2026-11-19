import type { EventUpdate, ReceptionEvent, SlackUser } from '#lib/receptionbot.ts';

// Matches maxIconBytes on the server.
export const MAX_ICON_BYTES = 256 * 1024;

const DEFAULT_COLOR = '#22c55e';

/** Form state for an event's details, shared by the create and edit pages. */
export interface EventDetailsDraft {
	name: string;
	/** Value of a datetime-local input: local time, no timezone. */
	startsAtLocal: string;
	/** Slack user ID of the point of contact, once one is picked. */
	contactId?: string;
	/** Text in the contact picker. */
	contactQuery: string;
	isPublic: boolean;
	useColor: boolean;
	primaryColor: string;
	/** A newly chosen icon, which replaces existingIcon. */
	iconFile?: File;
	/** Base64 icon already saved on the event; null if it has none or it was removed. */
	existingIcon: string | null;
	iconError?: string;
}

export function emptyDraft(): EventDetailsDraft {
	return {
		name: '',
		startsAtLocal: '',
		contactQuery: '',
		isPublic: true,
		useColor: false,
		primaryColor: DEFAULT_COLOR,
		existingIcon: null
	};
}

export function slackDisplayName(user: SlackUser): string {
	return user.real_name || user.display_name || user.name;
}

/** Formats an ISO timestamp as a datetime-local value in the browser's timezone. */
function toLocalInputValue(iso: string): string {
	const d = new Date(iso);
	const pad = (n: number) => String(n).padStart(2, '0');
	return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function draftFromEvent(event: ReceptionEvent, users: SlackUser[]): EventDetailsDraft {
	const contact = users.find((user) => user.id === event.contact);
	return {
		name: event.name,
		startsAtLocal: toLocalInputValue(event.starts_at),
		contactId: event.contact,
		// Falls back to the raw ID if the directory didn't load or no longer has this user.
		contactQuery: contact ? slackDisplayName(contact) : event.contact,
		isPublic: event.is_public,
		useColor: !!event.primary_color,
		primaryColor: event.primary_color ?? DEFAULT_COLOR,
		existingIcon: event.icon
	};
}

export function isDraftComplete(draft: EventDetailsDraft): boolean {
	return !!draft.name.trim() && !!draft.startsAtLocal && !!draft.contactId && !draft.iconError;
}

function readAsBase64(file: File): Promise<string> {
	return new Promise((resolve, reject) => {
		const reader = new FileReader();
		// The result is a data URL ("data:image/png;base64,..."); keep just the base64 payload.
		reader.onload = () => resolve((reader.result as string).split(',', 2)[1] ?? '');
		reader.onerror = () => reject(reader.error ?? new Error(`Couldn't read ${file.name}`));
		reader.readAsDataURL(file);
	});
}

/** Converts a complete draft into the fields create_event and update_event take. */
export async function draftToEvent(draft: EventDetailsDraft): Promise<EventUpdate> {
	if (!draft.contactId) throw new Error('A point of contact is required.');
	return {
		name: draft.name.trim(),
		// datetime-local has no timezone; Date reads it as the browser's local time.
		starts_at: new Date(draft.startsAtLocal).toISOString(),
		contact: draft.contactId,
		is_public: draft.isPublic,
		primary_color: draft.useColor ? draft.primaryColor : null,
		icon: draft.iconFile ? await readAsBase64(draft.iconFile) : draft.existingIcon
	};
}
