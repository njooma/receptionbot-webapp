import { createRobotClient, type RobotClient } from '@viamrobotics/sdk';
import { getHostAndCredentials } from './auth';

let machine: Promise<RobotClient> | undefined;

/** Shared connection to the machine this app is served for. */
export function getMachine(): Promise<RobotClient> {
	const { host, credentials } = getHostAndCredentials();
	machine ??= createRobotClient({
		host,
		credentials,
		signalingAddress: 'https://app.viam.com'
	}).catch((err) => {
		machine = undefined; // allow a later retry
		throw err;
	});
	return machine;
}
