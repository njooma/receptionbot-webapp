import { CameraClient } from '@viamrobotics/sdk';
import { getMachine } from './machine';

/**
 * Name of the camera that captures the image.
 * Notably, this is not the webcam that is shown to the user.
 */
const RESOURCE_NAME = 'visitor-photo';

async function portraitcam(): Promise<CameraClient> {
	return new CameraClient(await getMachine(), RESOURCE_NAME);
}

export async function capturePhoto(): Promise<void> {
	const client = await portraitcam();
	await client.doCommand({ capture: '' });
}

export async function latestImage(): Promise<Uint8Array> {
	const client = await portraitcam();
	const images = await client.getImages();
	return images.images[0].image;
}
