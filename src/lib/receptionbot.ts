import { createRobotClient, GenericComponentClient, type RobotClient } from '@viamrobotics/sdk';
import { getHostAndCredentials } from './auth';

/**
 * Name of the `njooma:receptionbot-web:webapp` component in the machine config.
 * Slack calls go through its DoCommand so the bot token stays on the machine.
 */
export const RESOURCE_NAME = 'webapp';

export interface SlackUser {
	id: string;
	name: string;
	real_name: string;
	display_name: string;
	image: string;
}

let machine: Promise<RobotClient> | undefined;

async function receptionbot(): Promise<GenericComponentClient> {
	const { host, credentials } = getHostAndCredentials();
	machine ??= createRobotClient({
		host,
		credentials,
		signalingAddress: 'https://app.viam.com'
	}).catch((err) => {
		machine = undefined; // allow a later retry
		throw err;
	});
	const client = await machine;
	return new GenericComponentClient(client, RESOURCE_NAME);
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
