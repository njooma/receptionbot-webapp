<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import HostPicker from '#lib/components/HostPicker.svelte';
	import LabeledInput from '#lib/components/LabeledInput.svelte';
	import { MAX_ICON_BYTES, type EventDetailsDraft } from '#lib/eventDetails.ts';
	import type { SlackUser } from '#lib/receptionbot.ts';

	interface Props {
		draft: EventDetailsDraft;
		users: SlackUser[];
		usersError?: string;
	}

	let { draft = $bindable(), users, usersError }: Props = $props();

	const iconFilePreviewUrl = $derived(draft.iconFile && URL.createObjectURL(draft.iconFile));
	const iconPreviewUrl = $derived(
		iconFilePreviewUrl ?? (draft.existingIcon && `data:image/jpeg;base64,${draft.existingIcon}`)
	);

	// Release the previous preview URL whenever the icon changes (and on unmount).
	$effect(() => {
		const url = iconFilePreviewUrl;
		return () => {
			if (url) URL.revokeObjectURL(url);
		};
	});

	function onIconChange(event: Event & { currentTarget: HTMLInputElement }): void {
		const file = event.currentTarget.files?.[0];
		draft.iconError = undefined;
		draft.iconFile = file;
		if (file && file.size > MAX_ICON_BYTES) {
			draft.iconError = `Icons can be at most ${MAX_ICON_BYTES / 1024} KB; this one is ${Math.ceil(file.size / 1024)} KB.`;
		}
	}

	function clearIcon(): void {
		draft.iconFile = undefined;
		draft.existingIcon = null;
		draft.iconError = undefined;
	}
</script>

<fieldset class="flex flex-col gap-6">
	<legend class="pb-6 font-mono text-xl text-white">Details</legend>
	<LabeledInput label="Event name" bind:value={draft.name} required />
	<LabeledInput label="Starts at" type="datetime-local" bind:value={draft.startsAtLocal} required />
	<HostPicker
		label="Point of contact"
		placeholder="Start typing a name"
		{users}
		bind:query={draft.contactQuery}
		onselect={(user) => (draft.contactId = user?.id)}
		disabled={!!usersError}
		helpText={usersError}
	/>
	<label class="flex items-center gap-3 font-mono text-gray-400">
		<input type="checkbox" bind:checked={draft.isPublic} />
		Public event
	</label>
	<div class="flex items-center gap-3 font-mono text-gray-400">
		<label class="flex items-center gap-3">
			<input type="checkbox" bind:checked={draft.useColor} />
			Primary color
		</label>
		<input
			type="color"
			bind:value={draft.primaryColor}
			disabled={!draft.useColor}
			aria-label="Primary color value"
			class="disabled:opacity-40"
		/>
	</div>
	<div class="flex flex-col gap-2 font-mono text-gray-400">
		<label class="flex flex-col gap-2">
			Icon (optional, up to {MAX_ICON_BYTES / 1024} KB)
			<input type="file" accept="image/*" onchange={onIconChange} />
		</label>
		{#if draft.iconFile || draft.existingIcon}
			<div class="flex items-center gap-4">
				{#if iconPreviewUrl && !draft.iconError}
					<img src={iconPreviewUrl} alt="Icon preview" class="size-16 object-contain" />
				{/if}
				<Button type="button" variant="ghost" class="w-auto" onclick={clearIcon}>
					Remove icon
				</Button>
			</div>
		{/if}
		{#if draft.iconError}
			<p class="text-sm text-red-400" role="alert">{draft.iconError}</p>
		{/if}
	</div>
</fieldset>
