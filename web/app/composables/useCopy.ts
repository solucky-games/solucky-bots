/** Copies an address and says so; when the browser will not let it, the toast shows the address instead. */
export function useCopy() {
  const toast = useToast();
  return async (text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      toast.add({ title: 'Address copied', icon: 'i-lucide-check', color: 'success', duration: 2_000 });
    } catch {
      toast.add({ title: 'Your browser did not let us copy it', description: text, color: 'warning' });
    }
  };
}
