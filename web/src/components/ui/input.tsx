import * as React from 'react';
import { cn } from '@/lib/utils';

export type InputProps = React.InputHTMLAttributes<HTMLInputElement>;

export const Input = React.forwardRef<HTMLInputElement, InputProps>(({ className, type, ...props }, ref) => (
  <input
    ref={ref}
    type={type}
    className={cn(
      'flex h-8 w-full rounded-lg border border-[#D8DCE3] bg-white px-2.5 py-1 text-xs text-[#111318] transition-shadow placeholder:text-[#98A2B3] focus:border-zinc-900 focus:ring-2 focus:ring-zinc-900/12 focus:outline-none disabled:cursor-not-allowed disabled:bg-zinc-50 disabled:opacity-60',
      className,
    )}
    {...props}
  />
));
Input.displayName = 'Input';
