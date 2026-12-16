import React, { createContext, useCallback, useContext, useRef, useState } from 'react';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';

interface ConfirmOptions {
  title?: string;
  description: string;
  confirmText?: string;
  cancelText?: string;
  destructive?: boolean;
}

interface ConfirmContextValue {
  confirm: (options: ConfirmOptions | string) => Promise<boolean>;
  promptPin: (title: string, placeholder?: string) => Promise<string | null>;
}

const ConfirmContext = createContext<ConfirmContextValue | null>(null);

export const ConfirmProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [confirmState, setConfirmState] = useState<(ConfirmOptions & { open: boolean }) | null>(null);
  const confirmResolver = useRef<((ok: boolean) => void) | null>(null);

  const [pinState, setPinState] = useState<{ open: boolean; title: string; placeholder: string; value: string } | null>(
    null,
  );
  const pinResolver = useRef<((val: string | null) => void) | null>(null);

  const confirm = useCallback((options: ConfirmOptions | string) => {
    const opts: ConfirmOptions = typeof options === 'string' ? { description: options } : options;
    return new Promise<boolean>((resolve) => {
      confirmResolver.current = resolve;
      setConfirmState({ open: true, ...opts });
    });
  }, []);

  const closeConfirm = (result: boolean) => {
    confirmResolver.current?.(result);
    confirmResolver.current = null;
    setConfirmState(null);
  };

  const promptPin = useCallback((title: string, placeholder = '请输入口令') => {
    return new Promise<string | null>((resolve) => {
      pinResolver.current = resolve;
      setPinState({ open: true, title, placeholder, value: '' });
    });
  }, []);

  const closePin = (value: string | null) => {
    pinResolver.current?.(value);
    pinResolver.current = null;
    setPinState(null);
  };

  return (
    <ConfirmContext.Provider value={{ confirm, promptPin }}>
      {children}

      <AlertDialog open={!!confirmState?.open} onOpenChange={(open) => !open && closeConfirm(false)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{confirmState?.title || '确认操作'}</AlertDialogTitle>
            <AlertDialogDescription>{confirmState?.description}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel onClick={() => closeConfirm(false)}>
              {confirmState?.cancelText || '取消'}
            </AlertDialogCancel>
            <AlertDialogAction destructive={confirmState?.destructive} onClick={() => closeConfirm(true)}>
              {confirmState?.confirmText || '确认'}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <Dialog open={!!pinState?.open} onOpenChange={(open) => !open && closePin(null)}>
        <DialogContent className="max-w-sm">
          <DialogHeader>
            <DialogTitle>{pinState?.title}</DialogTitle>
            <DialogDescription>身份切换口令校验</DialogDescription>
          </DialogHeader>
          <form
            className="space-y-3 p-5"
            onSubmit={(e) => {
              e.preventDefault();
              closePin(pinState?.value ?? '');
            }}
          >
            <Input
              type="password"
              autoFocus
              value={pinState?.value ?? ''}
              onChange={(e) => setPinState((prev) => (prev ? { ...prev, value: e.target.value } : null))}
              placeholder={pinState?.placeholder}
            />
            <div className="flex justify-end gap-2">
              <Button variant="outline" onClick={() => closePin(null)}>
                取消
              </Button>
              <Button type="submit">确认切换</Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </ConfirmContext.Provider>
  );
};

export function useConfirm(): ConfirmContextValue {
  const ctx = useContext(ConfirmContext);
  if (!ctx) throw new Error('useConfirm must be used inside ConfirmProvider');
  return ctx;
}
