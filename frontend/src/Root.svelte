<script lang="ts">
	import { QueryClient, QueryClientProvider } from '@tanstack/svelte-query';
	import App from './App.svelte';

	// The provider must wrap App: queries and useQueryClient() are created in
	// App's script during init and read the client from Svelte context.
	const queryClient = new QueryClient({
		defaultOptions: { queries: { refetchOnWindowFocus: true } }
	});
</script>

<QueryClientProvider client={queryClient}>
	<App />
</QueryClientProvider>
