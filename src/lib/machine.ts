import { createRobotClient, StreamClient, type RobotClient } from '@viamrobotics/sdk';
import { getHostAndCredentials } from './auth';

let machine: Promise<RobotClient> | undefined;
let streams: Promise<StreamClient> | undefined;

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

/** Shared stream client, since each one listens for every WebRTC track on the connection. */
export function getStreamClient(): Promise<StreamClient> {
	streams ??= getMachine()
		.then((client) => new StreamClient(client))
		.catch((err) => {
			streams = undefined;
			throw err;
		});
	return streams;
}
