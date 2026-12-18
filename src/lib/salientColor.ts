export interface RGB {
	r: number;
	g: number;
	b: number;
}

export interface SalientColor extends RGB {
	/** `#rrggbb` form of the color. */
	hex: string;
}

/** Anything that can be drawn onto a canvas, or a URL / Blob that resolves to an image. */
export type ImageInput = CanvasImageSource | string | Blob;

interface Options {
	/** Images are downscaled so their longest side is at most this many pixels. Default 64. */
	maxSize?: number;
	/** Number of hue buckets pixels are grouped into. Default 36 (10° each). */
	hueBuckets?: number;
	/** Pixels below this saturation (0–1) are ignored as greys. Default 0.2. */
	minSaturation?: number;
	/** Pixels below this brightness (0–1) are ignored as shadows. Default 0.25. */
	minValue?: number;
}

const DEFAULTS: Required<Options> = {
	maxSize: 64,
	hueBuckets: 36,
	minSaturation: 0.2,
	minValue: 0.25
};

/**
 * Finds the most salient, brightest color in raw RGBA pixel data (e.g. `ImageData.data`).
 *
 * Pixels are grouped by hue, and each pixel contributes `saturation * value²` to its group, so
 * vivid, bright regions win over large dull ones. Within the winning hue, only the most vivid
 * pixels (at least half as vivid as the most vivid one) are averaged, so dull shades of the same
 * hue don't muddy the result. If the image has no sufficiently colorful pixels (e.g. it is
 * greyscale), the brightest pixel is returned instead.
 */
export function salientColorFromPixels(
	data: ArrayLike<number>,
	options: Options = {}
): SalientColor {
	const { hueBuckets, minSaturation, minValue } = { ...DEFAULTS, ...options };

	const bucketWeights = new Float64Array(hueBuckets);
	const bucketPeaks = new Float64Array(hueBuckets);
	let brightest: RGB = { r: 0, g: 0, b: 0 };
	let brightestValue = -1;

	/** Returns the pixel's hue bucket and vividness weight, or `undefined` if it's skipped. */
	const classify = (i: number): { bucket: number; weight: number } | undefined => {
		if (data[i + 3] < 128) return undefined;
		const { h, s, v } = rgbToHsv(data[i], data[i + 1], data[i + 2]);
		if (s < minSaturation || v < minValue) return undefined;
		const bucket = Math.min(hueBuckets - 1, Math.floor((h / 360) * hueBuckets));
		return { bucket, weight: s * v * v };
	};

	for (let i = 0; i + 3 < data.length; i += 4) {
		if (data[i + 3] >= 128) {
			const v = Math.max(data[i], data[i + 1], data[i + 2]);
			if (v > brightestValue) {
				brightestValue = v;
				brightest = { r: data[i], g: data[i + 1], b: data[i + 2] };
			}
		}
		const px = classify(i);
		if (!px) continue;
		bucketWeights[px.bucket] += px.weight;
		bucketPeaks[px.bucket] = Math.max(bucketPeaks[px.bucket], px.weight);
	}

	let best = -1;
	for (let i = 0; i < hueBuckets; i++) {
		if (bucketWeights[i] > 0 && (best === -1 || bucketWeights[i] > bucketWeights[best])) best = i;
	}
	if (best === -1) return withHex(brightest);

	const threshold = bucketPeaks[best] / 2;
	let total = 0;
	let r = 0;
	let g = 0;
	let b = 0;
	for (let i = 0; i + 3 < data.length; i += 4) {
		const px = classify(i);
		if (!px || px.bucket !== best || px.weight < threshold) continue;
		total += px.weight;
		r += data[i] * px.weight;
		g += data[i + 1] * px.weight;
		b += data[i + 2] * px.weight;
	}

	return withHex({
		r: Math.round(r / total),
		g: Math.round(g / total),
		b: Math.round(b / total)
	});
}

/**
 * Finds the most salient, brightest color in an image. Accepts anything drawable to a canvas
 * (`<img>`, `<video>`, `<canvas>`, `ImageBitmap`, …), an image URL, or a `Blob`.
 *
 * Remote URLs must be served with CORS headers, otherwise the canvas is tainted and the pixels
 * can't be read.
 */
export async function getSalientColor(
	image: ImageInput,
	options: Options = {}
): Promise<SalientColor> {
	const { maxSize } = { ...DEFAULTS, ...options };
	const source = await toDrawable(image);

	const { width: srcWidth, height: srcHeight } = sourceSize(source);
	if (!srcWidth || !srcHeight) throw new Error('Image has no dimensions');

	const scale = Math.min(1, maxSize / Math.max(srcWidth, srcHeight));
	const width = Math.max(1, Math.round(srcWidth * scale));
	const height = Math.max(1, Math.round(srcHeight * scale));

	const canvas = document.createElement('canvas');
	canvas.width = width;
	canvas.height = height;
	const ctx = canvas.getContext('2d', { willReadFrequently: true });
	if (!ctx) throw new Error('2D canvas context unavailable');

	ctx.drawImage(source, 0, 0, width, height);
	// Free bitmaps we decoded ourselves; leave caller-provided sources alone.
	if (source !== image && source instanceof ImageBitmap) source.close();
	return salientColorFromPixels(ctx.getImageData(0, 0, width, height).data, options);
}

/**
 * Fetches the image at `url` and finds its most salient, brightest color.
 *
 * Remote URLs must be served with CORS headers. Pass `init` to customise the request, e.g. an
 * `AbortSignal` to cancel it or headers for an authenticated endpoint.
 */
export async function getSalientColorFromUrl(
	url: string | URL,
	options: Options = {},
	init?: RequestInit
): Promise<SalientColor> {
	const bitmap = await loadImageFromUrl(url, init);
	try {
		return await getSalientColor(bitmap, options);
	} finally {
		bitmap.close();
	}
}

/** Fetches the image at `url` and decodes it into an `ImageBitmap`. Call `close()` when done. */
export async function loadImageFromUrl(
	url: string | URL,
	init?: RequestInit
): Promise<ImageBitmap> {
	const res = await fetch(url, { mode: 'cors', ...init });
	if (!res.ok) throw new Error(`Failed to fetch image ${url}: ${res.status} ${res.statusText}`);

	const blob = await res.blob();
	if (blob.type && !blob.type.startsWith('image/')) {
		throw new Error(`Expected an image from ${url}, got ${blob.type}`);
	}
	return createImageBitmap(blob);
}

async function toDrawable(image: ImageInput): Promise<CanvasImageSource> {
	if (image instanceof Blob) return createImageBitmap(image);
	if (typeof image === 'string') return loadImageFromUrl(image);
	return image;
}

function sourceSize(source: CanvasImageSource): { width: number; height: number } {
	if (source instanceof HTMLImageElement)
		return { width: source.naturalWidth, height: source.naturalHeight };
	if (source instanceof HTMLVideoElement)
		return { width: source.videoWidth, height: source.videoHeight };
	if (source instanceof VideoFrame)
		return { width: source.displayWidth, height: source.displayHeight };
	if (source instanceof SVGImageElement) {
		return { width: source.width.baseVal.value, height: source.height.baseVal.value };
	}
	return { width: source.width, height: source.height };
}

function rgbToHsv(r: number, g: number, b: number): { h: number; s: number; v: number } {
	const rn = r / 255;
	const gn = g / 255;
	const bn = b / 255;
	const max = Math.max(rn, gn, bn);
	const min = Math.min(rn, gn, bn);
	const d = max - min;

	let h = 0;
	if (d !== 0) {
		if (max === rn) h = ((gn - bn) / d) % 6;
		else if (max === gn) h = (bn - rn) / d + 2;
		else h = (rn - gn) / d + 4;
		h *= 60;
		if (h < 0) h += 360;
	}

	return { h, s: max === 0 ? 0 : d / max, v: max };
}

function withHex(c: RGB): SalientColor {
	const hex = '#' + [c.r, c.g, c.b].map((n) => n.toString(16).padStart(2, '0')).join('');
	return { ...c, hex };
}
