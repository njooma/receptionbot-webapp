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
