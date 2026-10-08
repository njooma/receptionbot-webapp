import type { AccessToken, Credential } from '@viamrobotics/sdk';
import { getCookie, setCookie } from 'typescript-cookie';

const DEFAULT_HOST = 'default-host';

export interface HostAndCredentials {
	host: string;
	credentials: Credential;
	machineId: string | null;
}

export interface MultiMachineCredentials {
	accessToken: string;
	credentials: AccessToken;
}

/** Shape of the per-machine cookie set by Viam Apps. */
interface MachineCookie {
	apiKey?: { id?: string; key?: string };
	hostname?: string;
	machineId?: string;
}

/** Shape of the cookie written by `saveHostInfo`. */
interface SavedHostCookie {
	host?: string;
	id?: string;
	key?: string;
}

export function getHostAndCredentials(): HostAndCredentials {
	const host = getCookie('host');
	const apiKeyId = getCookie('api-key-id');
	const apiKeySecret = getCookie('api-key');
	if (host && apiKeyId && apiKeySecret) {
		return {
			host,
			credentials: {
				type: 'api-key',
				payload: apiKeySecret,
				authEntity: apiKeyId
			},
			machineId: null
		};
	}

	const parts = window.location.pathname.split('/');
	if (parts && parts.length >= 3 && parts[1] == 'machine') {
		const machineCookieKey = parts[2];
		const cookieData = getCookie(machineCookieKey);
		if (cookieData) {
			try {
				const parsed: MachineCookie = JSON.parse(cookieData);
				const id = parsed?.apiKey?.id;
				const key = parsed?.apiKey?.key;
				const h = parsed?.hostname;
				const machineId = parsed?.machineId || null;
				if (h && id && key) {
					return {
						host: h,
						credentials: { type: 'api-key', payload: key, authEntity: id },
						machineId
					};
				}
			} catch {
				// Invalid cookie data
			}
		}
	}

	const savedInputCookie = getCookie(DEFAULT_HOST);
	if (savedInputCookie) {
		try {
			const {
				host,
				id: apiKeyId,
				key: apiKeySecret
			}: SavedHostCookie = JSON.parse(savedInputCookie);
			if (host && apiKeyId && apiKeySecret) {
				return {
					host,
					credentials: { type: 'api-key', payload: apiKeySecret, authEntity: apiKeyId },
					machineId: null
				};
			}
		} catch {
			// Invalid cookie data
		}
	}

	return {
		host: '',
		credentials: { type: 'api-key', payload: '', authEntity: '' },
		machineId: null
	};
}

export function saveHostInfo(host: string, id: string, key: string): void {
	setCookie(DEFAULT_HOST, JSON.stringify({ host, key, id }));
}

export function getMultiMachineCredentials(): MultiMachineCredentials {
	const userTokenRaw = getCookie('userToken');
	if (!userTokenRaw) {
		return { accessToken: '', credentials: { type: 'access-token', payload: '' } };
	}
	try {
		const { access_token }: { access_token: string } = JSON.parse(userTokenRaw);
		return {
			accessToken: access_token,
			credentials: { type: 'access-token', payload: access_token }
		};
	} catch {
		return { accessToken: '', credentials: { type: 'access-token', payload: '' } };
	}
}
