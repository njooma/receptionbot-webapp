<script>
	import FlickerText from '#lib/components/FlickerText.svelte';
	import LabeledInput from '#lib/components/LabeledInput.svelte';
</script>

<main class="h-screen w-screen bg-black">
	<section class="m-auto w-3xl pt-6">
		<FlickerText text="Welcome" size="lg" />
		<form class="pt-6">
			<LabeledInput label="Your name" />
		</form>
	</section>
</main>
