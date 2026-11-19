import { beforeNavigate } from '$app/navigation';

/**
 * Asks before navigating away while hasChanges() is true. In-app navigation gets a confirm()
 * prompt; closing or reloading the tab gets the browser's own "leave site?" prompt.
 * Must be called during component initialization.
 */
export function confirmBeforeLeaving(
	hasChanges: () => boolean,
	message = 'You have unsaved changes. Leave without saving?'
): void {
	beforeNavigate((navigation) => {
		if (!hasChanges()) return;
		// For unloads, cancelling is what triggers the browser's built-in prompt.
		if (navigation.type === 'leave') {
			navigation.cancel();
		} else if (!confirm(message)) {
			navigation.cancel();
		}
	});
}
