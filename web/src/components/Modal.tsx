import React from 'react';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { cn } from '@/lib/utils';

interface ModalProps {
  open: boolean;
  title: string;
  onClose: () => void;
  children: React.ReactNode;
  maxWidthClass?: string;
}

export const Modal: React.FC<ModalProps> = ({ open, title, onClose, children, maxWidthClass = 'max-w-xl' }) => (
  <Dialog open={open} onOpenChange={(v) => !v && onClose()}>
    <DialogContent className={cn('p-0', maxWidthClass)}>
      <DialogHeader>
        <DialogTitle>{title}</DialogTitle>
      </DialogHeader>
      <div className="max-h-[80vh] overflow-y-auto p-5">{children}</div>
    </DialogContent>
  </Dialog>
);
