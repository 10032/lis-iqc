import { Toaster as Sonner, type ToasterProps } from 'sonner';

export const Toaster = (props: ToasterProps) => (
  <Sonner
    theme="light"
    toastOptions={{
      classNames: {
        toast:
          'rounded-xl border border-[#E4E7EC] bg-white text-[#111318] shadow-[0_8px_24px_rgba(15,23,42,0.08)] text-xs font-medium',
        description: 'text-[11px] text-[#667085]',
        actionButton: 'bg-zinc-900 text-white rounded-md px-2.5 py-1 text-[11px]',
        cancelButton: 'bg-zinc-100 text-zinc-700 rounded-md px-2.5 py-1 text-[11px]',
      },
    }}
    {...props}
  />
);
